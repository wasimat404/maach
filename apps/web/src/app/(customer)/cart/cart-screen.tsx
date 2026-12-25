"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ShoppingBag } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { AfterCut } from "@/components/after-cut";
import { InfoBanner } from "@/components/info-banner";
import { RegularSetup } from "@/components/regular-setup";
import { UsualDelivery } from "@/components/shop-status";
import { Stepper } from "@/components/stepper";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { api, describeError } from "@/lib/api";
import { retryWait } from "@/lib/backoff";
import { cartLines, clearCart, setLineGrams, type Cart } from "@/lib/cart";
import { rupees } from "@/lib/format";
import { haptic } from "@/lib/haptics";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { markJustPlaced } from "@/lib/just-placed";
import { attemptIsFor, forgetAttempt, keyFor, standingAttempt } from "@/lib/order-attempt";
import { useAgainWhenOnline } from "@/lib/connection";
import { getPlace } from "@/lib/place";
import { useCart } from "@/lib/use-cart";
import { useSession } from "@/lib/use-session";
import type { LineProblem } from "@/messages/en/cart";

type Address = Schemas["Address"];
type Quote = Schemas["Quote"];

// What the server makes of the cart as it stands.
type Pricing =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "priced"; quote: Quote }
  // Some lines cannot be sold; problems maps a line's position to why.
  | { status: "lines"; problems: Record<number, string> }
  | { status: "failed"; message: string };

const MAX_NOTE_LENGTH = 500;
// Long enough that tapping + three times is one request.
const PRICE_DELAY_MS = 300;

/** Reads "items[2]" style keys from a cart_invalid error into positions. */
function lineProblems(fields: Record<string, string> | undefined): Record<number, string> {
  const problems: Record<number, string> = {};
  for (const [field, message] of Object.entries(fields ?? {})) {
    const match = /^items\[(\d+)\]$/.exec(field);
    if (match) {
      problems[Number(match[1])] = message;
    }
  }
  return problems;
}

/** "750 g" or "1.5 kg", as the API writes a weight, in grams. Null for anything else. */
function gramsIn(text: string | undefined): number | null {
  const match = /^(\d+(?:\.\d+)?) (g|kg)$/.exec(text ?? "");
  if (!match) {
    return null;
  }
  return match[2] === "kg" ? Math.round(Number(match[1]) * 1000) : Number(match[1]);
}

/**
 * What the API's words for a line's problem amount to. They are English and
 * follow the fish's name ("has only 2 kg left"); recognising them by their
 * shape lets the other languages say the same in a sentence of their own.
 * Words that are not recognised come back as "unknown".
 */
function recognise(said: string, weight: (grams: number) => string): LineProblem {
  switch (said) {
    case "is no longer on sale":
      return { kind: "gone" };
    case "is in the cart twice in the same cut":
      return { kind: "twice" };
    case "is not offered in that cut":
      return { kind: "cut" };
  }
  const steps = /^is sold from (.+) in steps of (.+)$/.exec(said);
  const from = gramsIn(steps?.[1]);
  const step = gramsIn(steps?.[2]);
  if (from !== null && step !== null) {
    return { kind: "steps", from: weight(from), step: weight(step) };
  }
  const left = gramsIn(/^has only (.+) left$/.exec(said)?.[1]);
  if (left !== null) {
    return { kind: "left", weight: weight(left) };
  }
  return { kind: "unknown" };
}

// How many times an order that got no answer is sent again before the person is asked to.
const PLACE_RETRIES = 2;

function CartScreen() {
  const cart = useCart();
  const session = useSession();
  const router = useRouter();
  const words = useT();
  const t = words.cart;
  const f = useFormat();
  const named = useNames();
  const errors = words.errors;
  const signedIn = session.status === "signed-in";

  const [addresses, setAddresses] = React.useState<Address[] | null>(null);
  // The addresses could not be fetched. Without them there is nothing to
  // deliver to and no button to press, so the screen has to say so and offer
  // another try; it used to show the fish and nothing below them.
  const [addressesFailed, setAddressesFailed] = React.useState(false);
  const [addressTries, setAddressTries] = React.useState(0);
  const [addressId, setAddressId] = React.useState<string | null>(null);
  const [pricing, setPricing] = React.useState<Pricing>({ status: "idle" });
  const [note, setNote] = React.useState("");
  const [placing, setPlacing] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);

  React.useEffect(() => {
    if (!signedIn) {
      setAddresses(null);
      return;
    }
    let cancelled = false;
    setAddressesFailed(false);
    api
      .GET("/v1/me/addresses")
      .then(({ data }) => {
        if (cancelled) {
          return;
        }
        if (!data) {
          setAddressesFailed(true);
          return;
        }
        setAddresses(data.items);
        // Start from the address the customer was browsing from, if it was
        // one of theirs, and otherwise from their default.
        const place = getPlace();
        const browsing = place.status === "chosen" ? place.place.addressId : undefined;
        const first = data.items.find((a) => a.id === browsing) ?? data.items.find((a) => a.is_default) ?? data.items[0];
        setAddressId((current) => current ?? first?.id ?? null);
      })
      .catch(() => {
        if (!cancelled) {
          setAddressesFailed(true);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [signedIn, addressTries]);
  const fetchAddressesAgain = React.useCallback(() => setAddressTries((n) => n + 1), []);
  useAgainWhenOnline(addressesFailed, fetchAddressesAgain);

  // An order sent a moment ago that was never answered: the page was
  // reloaded, or the phone put it to sleep. Its address and its note are put
  // back as they were sent, and the customer is told what happened, so that
  // pressing the button now is that same order again and not a second one.
  const restored = React.useRef(false);
  React.useEffect(() => {
    if (restored.current || !cart || addresses === null) {
      return;
    }
    restored.current = true;
    const standing = standingAttempt(window.localStorage, Date.now());
    if (!standing || !attemptIsFor(standing, cart.store.id, cartLines(cart))) {
      return;
    }
    if (addresses.some((a) => a.id === standing.order.address_id)) {
      setAddressId(standing.order.address_id);
    }
    setNote(standing.order.customer_note ?? "");
    setError(t.unsure);
  }, [cart, addresses, t.unsure]);

  // The cart is priced by the server whenever it or the address changes. Only
  // the latest answer counts.
  const latestPricing = React.useRef(0);
  const price = React.useCallback(async (c: Cart, to: string) => {
    const request = ++latestPricing.current;
    try {
      const { data, error: failure, response } = await api.POST("/v1/cart/price", {
        body: { vendor_id: c.store.id, address_id: to, items: cartLines(c) },
      });
      if (request !== latestPricing.current) {
        return;
      }
      if (data) {
        setPricing({ status: "priced", quote: data });
      } else if (failure?.error.code === "cart_invalid") {
        setPricing({ status: "lines", problems: lineProblems(failure.error.fields) });
      } else {
        setPricing({ status: "failed", message: describeError(failure, response, errors) });
      }
    } catch {
      if (request === latestPricing.current) {
        setPricing({ status: "failed", message: errors.network });
      }
    }
  }, [errors]);

  React.useEffect(() => {
    if (!cart || !addressId || !signedIn) {
      latestPricing.current++;
      setPricing({ status: "idle" });
      return;
    }
    setPricing((current) => (current.status === "priced" ? current : { status: "loading" }));
    setError(null);
    const timer = window.setTimeout(() => void price(cart, addressId), PRICE_DELAY_MS);
    return () => window.clearTimeout(timer);
  }, [cart, addressId, signedIn, price]);

  const place = async () => {
    if (!cart || !addressId) {
      return;
    }
    const order = {
      vendor_id: cart.store.id,
      address_id: addressId,
      items: cartLines(cart),
      payment_method: "cod" as const,
      customer_note: note.trim() || null,
    };
    // One key per attempt at one order, kept where a reload cannot lose it
    // (lib/order-attempt). A retry after a lost response reuses it, so the
    // order is created once; any change to what is being ordered is a new
    // attempt and gets a new key.
    const key = keyFor(order, window.localStorage, Date.now(), () => crypto.randomUUID());
    const body = {
      ...order,
      // The total on the button being pressed. If the shop has changed a
      // price since it was worked out, the order is refused, not placed at a
      // total nobody saw. It is not part of what the key stands for: the
      // same order at a total the shop has since changed is still that order.
      ...(pricing.status === "priced" ? { expected_total_paise: pricing.quote.total_paise } : {}),
    };

    setPlacing(true);
    setError(null);
    try {
      // A request that never got an answer is sent again, twice at most, a
      // moment apart: most dropped connections are back within seconds. It
      // carries the same key each time, so however many arrive, one order is
      // made, and whichever answer comes back is the answer.
      const send = () => api.POST("/v1/orders", { params: { header: { "Idempotency-Key": key } }, body });
      let answer: Awaited<ReturnType<typeof send>> | undefined;
      for (let tries = 1; answer === undefined; tries++) {
        try {
          answer = await send();
        } catch (reason) {
          if (tries > PLACE_RETRIES) {
            throw reason;
          }
          await new Promise((resolve) => window.setTimeout(resolve, retryWait(tries, Math.random())));
        }
      }
      const { data, error: failure, response } = answer;
      if (data) {
        forgetAttempt(window.localStorage);
        clearCart();
        markJustPlaced(data.id);
        router.replace(`/orders/${data.id}`);
        return;
      }
      if (failure?.error.code === "cart_invalid") {
        // Something sold while the customer was deciding; show which.
        setPricing({ status: "lines", problems: lineProblems(failure.error.fields) });
      }
      if (failure?.error.code === "price_changed") {
        // Show the new total under the message, so the next press agrees to it.
        void price(cart, addressId);
      }
      haptic("warning");
      setError(describeError(failure, response, errors));
    } catch {
      // The request may or may not have arrived. Pressing the button again
      // sends the same key, so it cannot order twice; say so, since "did it
      // go through?" is the one thing the person is wondering.
      haptic("warning");
      setError(t.unsure);
    } finally {
      setPlacing(false);
    }
  };

  if (!cart) {
    return (
      <main className="pb-10">
        <TopBar title={t.title} back={{ href: "/", label: t.back }} />
        <div className="flex animate-rise flex-col items-center px-gutter pt-16 text-center">
          <span className="flex size-20 items-center justify-center rounded-chip bg-primary-soft text-primary">
            <ShoppingBag className="size-9" aria-hidden="true" />
          </span>
          <h2 className="mt-6 text-xl text-text">{t.empty.title}</h2>
          <p className="mt-2 max-w-[28ch] text-sm text-text-secondary">{t.empty.body}</p>
          <Button asChild className="mt-6">
            <Link href="/">{t.empty.find}</Link>
          </Button>
        </div>
      </main>
    );
  }

  const quote = pricing.status === "priced" ? pricing.quote : null;
  const problems = pricing.status === "lines" ? pricing.problems : {};
  const canPay = quote?.payment_methods.includes("cod") ?? false;
  const ready = quote !== null && quote.store_open && quote.meets_minimum && canPay;

  return (
    <main className="pb-10">
      <TopBar
        title={t.title}
        subtitle={t.from(cart.store.name)}
        back={{ href: `/v/${cart.store.slug}`, label: cart.store.name }}
      />

      <div className="px-gutter pt-5">
        <ul className="grid gap-card-gap">
          {cart.lines.map((line, i) => {
            // By what the line is, not by where it stands: while a new price
            // is on its way the old quote still has the line just removed,
            // and by position the next fish would be shown at its price.
            const priced = quote?.items.find((q) => q.vendor_item_id === line.itemId && q.cut_code === line.cutCode);
            const fish = named(line.names).name;
            const problem = problems[i];
            return (
              <li key={`${line.itemId}:${line.cutCode}`}>
                <Card elevation="raised">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h2 className="font-heading text-text">{fish}</h2>
                      <p className="text-sm text-text-secondary">{named(line.cutNames).name}</p>
                      {priced ? (
                        <AfterCut
                          grams={priced.quantity_grams}
                          afterCutPercent={priced.after_cut_percent}
                          piecesPerKg={priced.pieces_per_kg}
                          className="mt-1"
                        />
                      ) : null}
                    </div>
                    {priced ? (
                      <p key={priced.line_total_paise} className="tabular shrink-0 animate-fade font-heading text-text">
                        {rupees(priced.line_total_paise)}
                      </p>
                    ) : null}
                  </div>
                  <div className="mt-4 flex items-center justify-between gap-3">
                    <Stepper
                      label={f.weight(line.grams)}
                      less={{
                        // At the minimum, one step down takes the line out of the cart.
                        label: line.grams <= line.minGrams ? words.shop.stepper.remove(fish) : words.shop.stepper.less(fish),
                        onPress: () => setLineGrams(line.itemId, line.cutCode, line.grams - line.stepGrams),
                      }}
                      more={{
                        label: words.shop.stepper.more(fish),
                        onPress: () => setLineGrams(line.itemId, line.cutCode, line.grams + line.stepGrams),
                      }}
                    />
                    <button
                      type="button"
                      className="rounded-button px-2 py-1 text-sm font-heading text-danger focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-danger"
                      onClick={() => setLineGrams(line.itemId, line.cutCode, 0)}
                    >
                      {t.remove}
                    </button>
                  </div>
                  {problem ? (
                    <p role="alert" className="mt-3 text-sm text-danger">
                      {t.lineProblem(fish, problem, recognise(problem, f.weight))}
                    </p>
                  ) : null}
                </Card>
              </li>
            );
          })}
        </ul>

        {session.status === "signed-out" ? (
          <Card elevation="raised" className="mt-6">
            <p className="text-sm text-text-secondary">{t.signIn.body}</p>
            <Button asChild fullWidth className="mt-4">
              <Link href="/login?next=/cart">{t.signIn.action}</Link>
            </Button>
          </Card>
        ) : null}

        {signedIn && addresses === null && addressesFailed ? (
          <Card elevation="raised" className="mt-6">
            <p role="alert" className="text-sm text-danger">
              {errors.network}
            </p>
            <Button fullWidth variant="secondary" className="mt-4" onClick={fetchAddressesAgain}>
              {words.chrome.tryAgain}
            </Button>
          </Card>
        ) : null}
        {signedIn && addresses === null && !addressesFailed ? (
          <Card elevation="raised" className="mt-6" aria-busy="true">
            <Skeleton className="w-1/3" />
            <Skeleton className="mt-3 w-full" />
          </Card>
        ) : null}

        {signedIn && addresses !== null && addresses.length === 0 ? (
          <Card elevation="raised" className="mt-6">
            <p className="text-sm text-text-secondary">{t.noAddress.body}</p>
            <Button asChild fullWidth className="mt-4">
              <Link href="/account/addresses">{t.noAddress.action}</Link>
            </Button>
          </Card>
        ) : null}

        {signedIn && addresses !== null && addresses.length > 0 ? (
          <>
            <section className="mt-6">
              <label htmlFor="deliver-to" className="text-sm font-heading text-text">
                {t.deliverTo}
              </label>
              <Select id="deliver-to" className="mt-2" value={addressId ?? ""} onChange={(e) => setAddressId(e.target.value)}>
                {addresses.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.label}: {a.line1}, {a.pincode}
                  </option>
                ))}
              </Select>
              {/* How long it usually takes to get there, where the shop has delivered enough to say. */}
              {quote ? <UsualDelivery shop={quote.store} full className="mt-3" /> : null}
            </section>

            <div aria-live="polite">
              {pricing.status === "loading" ? (
                <>
                  <p className="sr-only">{t.pricing}</p>
                  <Card elevation="raised" className="mt-6">
                    <Skeleton className="w-full" />
                    <Skeleton className="mt-3 w-full" />
                    <Skeleton className="mt-4 h-6 w-1/2" />
                  </Card>
                </>
              ) : null}
              {pricing.status === "failed" ? (
                <div role="alert" className="mt-6 rounded-card bg-danger-soft p-4 text-sm text-danger">
                  <p>{pricing.message}</p>
                  <Button variant="secondary" className="mt-3" onClick={() => void price(cart, addressId ?? "")}>
                    {words.chrome.tryAgain}
                  </Button>
                </div>
              ) : null}
              {pricing.status === "lines" ? (
                <p role="alert" className="mt-6 rounded-card bg-danger-soft p-4 text-sm text-danger">
                  {t.linesRefused}
                </p>
              ) : null}
            </div>

            {quote ? (
              <>
                <Card elevation="raised" className="mt-6 animate-fade">
                  <dl className="tabular grid gap-2 text-sm">
                    <div className="flex justify-between gap-3">
                      <dt className="text-text-secondary">{t.bill.fish}</dt>
                      <dd className="text-text">{rupees(quote.subtotal_paise)}</dd>
                    </div>
                    {quote.cutting_paise > 0 ? (
                      <div className="flex justify-between gap-3">
                        <dt className="text-text-secondary">{t.bill.cutting}</dt>
                        <dd className="text-text">{rupees(quote.cutting_paise)}</dd>
                      </div>
                    ) : null}
                    <div className="flex justify-between gap-3">
                      <dt className="text-text-secondary">{t.bill.delivery}</dt>
                      <dd className="text-text">
                        {quote.delivery_fee_paise === 0 ? t.bill.free : rupees(quote.delivery_fee_paise)}
                      </dd>
                    </div>
                    <div className="mt-1 flex items-baseline justify-between gap-3 border-t border-border pt-3">
                      <dt className="text-base font-heading text-text">{t.bill.total}</dt>
                      <dd className="text-xl font-heading text-text">{rupees(quote.total_paise)}</dd>
                    </div>
                  </dl>
                </Card>

                {!quote.store_open ? (
                  <InfoBanner className="mt-4">
                    {quote.next_open_at
                      ? t.closed(cart.store.name, f.opensAt(quote.next_open_at))
                      : t.closedForNow(cart.store.name)}
                  </InfoBanner>
                ) : null}
                {!quote.meets_minimum ? (
                  <InfoBanner className="mt-4">{t.belowMinimum(rupees(quote.min_order_paise))}</InfoBanner>
                ) : null}
                {/* Said only when it would change something: the minimum is met, a fee is being charged, and there is an amount that saves it. */}
                {quote.meets_minimum &&
                quote.delivery_fee_paise > 0 &&
                quote.free_delivery_above_paise !== null &&
                quote.subtotal_paise + quote.cutting_paise < quote.free_delivery_above_paise ? (
                  <InfoBanner className="mt-4">
                    {t.freeDeliveryAt(rupees(quote.free_delivery_above_paise - quote.subtotal_paise - quote.cutting_paise))}
                  </InfoBanner>
                ) : null}
                {!canPay ? (
                  <InfoBanner className="mt-4">{t.noCash}</InfoBanner>
                ) : null}

                <section className="mt-6">
                  <label htmlFor="note" className="text-sm font-heading text-text">
                    {t.note.label}
                  </label>
                  <Textarea
                    id="note"
                    className="mt-2"
                    rows={2}
                    maxLength={MAX_NOTE_LENGTH}
                    value={note}
                    onChange={(e) => setNote(e.target.value)}
                    placeholder={t.note.placeholder}
                  />
                </section>

                <p className="mt-6 text-sm text-text-secondary">{t.payCash(rupees(quote.total_paise))}</p>
              </>
            ) : null}

            {error ? (
              <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
                {error}
              </p>
            ) : null}

            <Button fullWidth className="mt-4" disabled={!ready || placing} onClick={() => void place()}>
              {placing ? t.placing : quote ? t.placeFor(rupees(quote.total_paise)) : t.place}
            </Button>
            {/* The same cart on the days the customer chooses. The shop need not be open now for that. */}
            {quote && addressId && quote.meets_minimum && canPay ? (
              <RegularSetup
                cart={{ vendor_id: cart.store.id, address_id: addressId, items: cartLines(cart) }}
                shop={cart.store.name}
                totalPaise={quote.total_paise}
              />
            ) : null}
          </>
        ) : null}
      </div>
    </main>
  );
}

export { CartScreen };
