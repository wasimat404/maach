"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ShoppingBag } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { InfoBanner } from "@/components/info-banner";
import { Stepper } from "@/components/stepper";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Select } from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { api, describeError, NETWORK_ERROR } from "@/lib/api";
import { cartLines, clearCart, setLineGrams, type Cart } from "@/lib/cart";
import { opensAt, rupees, weight } from "@/lib/format";
import { haptic } from "@/lib/haptics";
import { markJustPlaced } from "@/lib/just-placed";
import { getPlace } from "@/lib/place";
import { useCart } from "@/lib/use-cart";
import { useSession } from "@/lib/use-session";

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

function CartScreen() {
  const cart = useCart();
  const session = useSession();
  const router = useRouter();
  const signedIn = session.status === "signed-in";

  const [addresses, setAddresses] = React.useState<Address[] | null>(null);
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
    api
      .GET("/v1/me/addresses")
      .then(({ data }) => {
        if (cancelled || !data) {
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
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [signedIn]);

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
        setPricing({ status: "failed", message: describeError(failure, response) });
      }
    } catch {
      if (request === latestPricing.current) {
        setPricing({ status: "failed", message: NETWORK_ERROR });
      }
    }
  }, []);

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

  // One key per attempt at one cart. A retry after a lost response reuses it,
  // so the order is created once; any change to what is being ordered is a
  // new attempt and gets a new key.
  const attempt = React.useRef<{ key: string; of: string } | null>(null);

  const place = async () => {
    if (!cart || !addressId) {
      return;
    }
    const body = {
      vendor_id: cart.store.id,
      address_id: addressId,
      items: cartLines(cart),
      payment_method: "cod" as const,
      customer_note: note.trim() || null,
      // The total on the button being pressed. If the shop has changed a
      // price since it was worked out, the order is refused, not placed at a
      // total nobody saw.
      ...(pricing.status === "priced" ? { expected_total_paise: pricing.quote.total_paise } : {}),
    };
    const of = JSON.stringify(body);
    if (attempt.current?.of !== of) {
      attempt.current = { key: crypto.randomUUID(), of };
    }

    setPlacing(true);
    setError(null);
    try {
      const { data, error: failure, response } = await api.POST("/v1/orders", {
        params: { header: { "Idempotency-Key": attempt.current.key } },
        body,
      });
      if (data) {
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
      setError(describeError(failure, response));
    } catch {
      // The request may or may not have arrived. Pressing the button again
      // sends the same key, so it cannot order twice.
      setError(NETWORK_ERROR);
    } finally {
      setPlacing(false);
    }
  };

  if (!cart) {
    return (
      <main className="pb-10">
        <TopBar title="Your cart" back={{ href: "/", label: "All shops" }} />
        <div className="flex animate-rise flex-col items-center px-gutter pt-16 text-center">
          <span className="flex size-20 items-center justify-center rounded-chip bg-primary-soft text-primary">
            <ShoppingBag className="size-9" aria-hidden="true" />
          </span>
          <h2 className="mt-6 text-xl text-text">Nothing in it yet</h2>
          <p className="mt-2 max-w-[28ch] text-sm text-text-secondary">Pick a shop and add some fish.</p>
          <Button asChild className="mt-6">
            <Link href="/">Find fish shops</Link>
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
        title="Your cart"
        subtitle={`From ${cart.store.name}`}
        back={{ href: `/v/${cart.store.slug}`, label: cart.store.name }}
      />

      <div className="px-gutter pt-5">
        <ul className="grid gap-card-gap">
          {cart.lines.map((line, i) => {
            const priced = quote?.items[i];
            return (
              <li key={`${line.itemId}:${line.cutCode}`}>
                <Card elevation="raised">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h2 className="font-heading text-text">{line.names.en}</h2>
                      <p className="text-sm text-text-secondary">{line.cutNames.en}</p>
                    </div>
                    {priced ? (
                      <p key={priced.line_total_paise} className="tabular shrink-0 animate-fade font-heading text-text">
                        {rupees(priced.line_total_paise)}
                      </p>
                    ) : null}
                  </div>
                  <div className="mt-4 flex items-center justify-between gap-3">
                    <Stepper
                      label={weight(line.grams)}
                      less={{
                        // At the minimum, one step down takes the line out of the cart.
                        label: line.grams <= line.minGrams ? `Remove ${line.names.en}` : `Less ${line.names.en}`,
                        onPress: () => setLineGrams(line.itemId, line.cutCode, line.grams - line.stepGrams),
                      }}
                      more={{
                        label: `More ${line.names.en}`,
                        onPress: () => setLineGrams(line.itemId, line.cutCode, line.grams + line.stepGrams),
                      }}
                    />
                    <button
                      type="button"
                      className="rounded-button px-2 py-1 text-sm font-heading text-danger focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-danger"
                      onClick={() => setLineGrams(line.itemId, line.cutCode, 0)}
                    >
                      Remove
                    </button>
                  </div>
                  {problems[i] ? (
                    <p role="alert" className="mt-3 text-sm text-danger">
                      {line.names.en} {problems[i]}.
                    </p>
                  ) : null}
                </Card>
              </li>
            );
          })}
        </ul>

        {session.status === "signed-out" ? (
          <Card elevation="raised" className="mt-6">
            <p className="text-sm text-text-secondary">Sign in to see the total and place your order.</p>
            <Button asChild fullWidth className="mt-4">
              <Link href="/login?next=/cart">Sign in to order</Link>
            </Button>
          </Card>
        ) : null}

        {signedIn && addresses !== null && addresses.length === 0 ? (
          <Card elevation="raised" className="mt-6">
            <p className="text-sm text-text-secondary">Add the address you want this delivered to.</p>
            <Button asChild fullWidth className="mt-4">
              <Link href="/account/addresses">Add an address</Link>
            </Button>
          </Card>
        ) : null}

        {signedIn && addresses !== null && addresses.length > 0 ? (
          <>
            <section className="mt-6">
              <label htmlFor="deliver-to" className="text-sm font-heading text-text">
                Deliver to
              </label>
              <Select id="deliver-to" className="mt-2" value={addressId ?? ""} onChange={(e) => setAddressId(e.target.value)}>
                {addresses.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.label}: {a.line1}, {a.pincode}
                  </option>
                ))}
              </Select>
            </section>

            <div aria-live="polite">
              {pricing.status === "loading" ? (
                <>
                  <p className="sr-only">Working out the total…</p>
                  <Card elevation="raised" className="mt-6">
                    <Skeleton className="w-full" />
                    <Skeleton className="mt-3 w-full" />
                    <Skeleton className="mt-4 h-6 w-1/2" />
                  </Card>
                </>
              ) : null}
              {pricing.status === "failed" ? (
                <p role="alert" className="mt-6 rounded-card bg-danger-soft p-4 text-sm text-danger">
                  {pricing.message}
                </p>
              ) : null}
              {pricing.status === "lines" ? (
                <p role="alert" className="mt-6 rounded-card bg-danger-soft p-4 text-sm text-danger">
                  Some of the fish in your cart cannot be ordered as it is. Change or remove the lines marked above.
                </p>
              ) : null}
            </div>

            {quote ? (
              <>
                <Card elevation="raised" className="mt-6 animate-fade">
                  <dl className="tabular grid gap-2 text-sm">
                    <div className="flex justify-between gap-3">
                      <dt className="text-text-secondary">Fish</dt>
                      <dd className="text-text">{rupees(quote.subtotal_paise)}</dd>
                    </div>
                    {quote.cutting_paise > 0 ? (
                      <div className="flex justify-between gap-3">
                        <dt className="text-text-secondary">Cutting</dt>
                        <dd className="text-text">{rupees(quote.cutting_paise)}</dd>
                      </div>
                    ) : null}
                    <div className="flex justify-between gap-3">
                      <dt className="text-text-secondary">Delivery</dt>
                      <dd className="text-text">
                        {quote.delivery_fee_paise === 0 ? "Free" : rupees(quote.delivery_fee_paise)}
                      </dd>
                    </div>
                    <div className="mt-1 flex items-baseline justify-between gap-3 border-t border-border pt-3">
                      <dt className="text-base font-heading text-text">Total</dt>
                      <dd className="text-xl font-heading text-text">{rupees(quote.total_paise)}</dd>
                    </div>
                  </dl>
                </Card>

                {!quote.store_open ? (
                  <InfoBanner className="mt-4">
                    {cart.store.name} is closed.{" "}
                    {quote.next_open_at ? `${opensAt(quote.next_open_at)}.` : "It is not taking orders at the moment."} Your
                    cart will keep.
                  </InfoBanner>
                ) : null}
                {!quote.meets_minimum ? (
                  <InfoBanner className="mt-4">
                    This shop&apos;s minimum order is {rupees(quote.min_order_paise)} before delivery. Add a little more.
                  </InfoBanner>
                ) : null}
                {!canPay ? (
                  <InfoBanner className="mt-4">
                    This shop does not take cash on delivery, and paying online is not available yet.
                  </InfoBanner>
                ) : null}

                <section className="mt-6">
                  <label htmlFor="note" className="text-sm font-heading text-text">
                    Note for the shop (optional)
                  </label>
                  <Textarea
                    id="note"
                    className="mt-2"
                    rows={2}
                    maxLength={MAX_NOTE_LENGTH}
                    value={note}
                    onChange={(e) => setNote(e.target.value)}
                    placeholder="Medium pieces, please"
                  />
                </section>

                <p className="mt-6 text-sm text-text-secondary">
                  Pay {rupees(quote.total_paise)} in cash when your fish arrives.
                </p>
              </>
            ) : null}

            {error ? (
              <p role="alert" className="mt-4 rounded-card bg-danger-soft p-4 text-sm text-danger">
                {error}
              </p>
            ) : null}

            <Button fullWidth className="mt-4" disabled={!ready || placing} onClick={() => void place()}>
              {placing ? "Placing your order…" : quote ? `Place order · ${rupees(quote.total_paise)}` : "Place order"}
            </Button>
          </>
        ) : null}
      </div>
    </main>
  );
}

export { CartScreen };
