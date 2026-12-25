"use client";

import * as React from "react";
import { usePathname, useRouter } from "next/navigation";
import { Printer } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { api, describeError } from "@/lib/api";
import { rupees } from "@/lib/format";
import { useFormat, useNames, useT } from "@/lib/i18n/provider";
import { useSession } from "@/lib/use-session";

type Order = Schemas["Order"];

type Page = { status: "loading" } | { status: "missing" } | { status: "failed"; message: string } | { status: "ready"; order: Order };

/**
 * An order as a receipt: who it was from and to, each line with its weight
 * and rate, and what it came to. Every amount on it is the API's own; nothing
 * is worked out again here, so it cannot disagree with the order.
 *
 * It is made to be printed: on paper, or to a PDF, which is what "print"
 * means on a phone. The bars round the page and the button itself are left
 * off the paper.
 */
function ReceiptScreen({ id }: { id: string }) {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const words = useT();
  const t = words.receipt;
  const errors = words.errors;
  const [page, setPage] = React.useState<Page>({ status: "loading" });

  React.useEffect(() => {
    if (session.status === "signed-out") {
      router.replace(`/login?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname]);

  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (!signedIn) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const { data, error, response } = await api.GET("/v1/orders/{id}", { params: { path: { id } } });
        if (cancelled) {
          return;
        }
        setPage(
          data
            ? { status: "ready", order: data }
            : response.status === 404
              ? { status: "missing" }
              : { status: "failed", message: describeError(error, response, errors) },
        );
      } catch {
        if (!cancelled) {
          setPage({ status: "failed", message: errors.network });
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [signedIn, id, errors]);

  return (
    <main className="pb-10">
      <div className="print:hidden">
        <TopBar title={t.title} back={{ href: `/orders/${id}`, label: t.back }} />
      </div>
      <div className="px-gutter pt-5 print:px-0 print:pt-0">
        {!signedIn || page.status === "loading" ? <ListSkeleton label={words.chrome.loading} /> : null}
        {signedIn && page.status === "missing" ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {t.missing}
          </p>
        ) : null}
        {signedIn && page.status === "failed" ? (
          <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
            {page.message}
          </p>
        ) : null}
        {signedIn && page.status === "ready" ? <Receipt order={page.order} /> : null}
      </div>
    </main>
  );
}

function Receipt({ order }: { order: Order }) {
  const words = useT();
  const t = words.receipt;
  const f = useFormat();
  const named = useNames();
  const delivered = order.status === "delivered" && order.delivered_at;

  return (
    <>
      <article className="rounded-card border border-border bg-card p-card shadow-card print:rounded-none print:border-0 print:p-0 print:shadow-none">
        {/* On a phone the number and the dates each get a line of their own; side by side they both wrap. */}
        <header className="flex flex-col gap-2 border-b border-border pb-4 sm:flex-row sm:items-start sm:justify-between print:flex-row print:items-start print:justify-between">
          <div>
            <p className="font-heading text-lg text-primary">MAACH</p>
            <h1 className="mt-1 whitespace-nowrap text-xl text-text">{t.order(order.number)}</h1>
          </div>
          <div className="tabular text-sm text-text-secondary sm:text-right print:text-right">
            <p>{t.placed(f.dateTime(order.placed_at ?? order.created_at))}</p>
            {delivered ? <p>{t.delivered(f.dateTime(delivered))}</p> : <p>{words.orders.status[order.status].label}</p>}
          </div>
        </header>

        <dl className="grid gap-4 border-b border-border py-4 text-sm sm:grid-cols-2 print:grid-cols-2">
          <div>
            <dt className="text-xs font-heading uppercase tracking-wide text-text-muted">{t.from}</dt>
            <dd className="mt-1 text-text">{order.store.name}</dd>
            <dd className="tabular text-text-secondary">{order.store.phone}</dd>
          </div>
          <div>
            <dt className="text-xs font-heading uppercase tracking-wide text-text-muted">{delivered ? t.to : t.toPending}</dt>
            <dd className="mt-1 text-text">
              {[order.address.line1, order.address.line2, order.address.landmark].filter(Boolean).join(", ")}
            </dd>
            <dd className="tabular text-text-secondary">
              {order.address.city} {order.address.pincode}
            </dd>
            {order.customer_phone ? <dd className="tabular text-text-secondary">{order.customer_phone}</dd> : null}
          </div>
        </dl>

        <table className="tabular mt-4 w-full text-sm">
          <thead>
            <tr className="text-left text-xs font-heading uppercase tracking-wide text-text-muted">
              <th scope="col" className="pb-2 font-heading">
                {t.item}
              </th>
              <th scope="col" className="pb-2 pl-3 text-right font-heading">
                {t.weight}
              </th>
              <th scope="col" className="pb-2 pl-3 text-right font-heading">
                {t.amount}
              </th>
            </tr>
          </thead>
          <tbody>
            {order.items.map((item) => (
              <tr key={`${item.vendor_item_id}:${item.cut_code}`} className="border-t border-border align-top">
                <td className="py-2">
                  <span className="text-text">{named(item.names).name}</span>
                  <span className="text-text-secondary"> · {named(item.cut_names).name}</span>
                  {/* The rate goes under the name: a fourth column does not fit a phone. */}
                  <span className="block text-xs text-text-secondary">
                    <span className="sr-only">{t.rate}: </span>
                    {rupees(item.price_per_kg_paise)}
                    {words.units.perKg}
                    {item.cut_surcharge_per_kg_paise > 0
                      ? ` ${t.cuttingRate(`${rupees(item.cut_surcharge_per_kg_paise)}${words.units.perKg}`)}`
                      : ""}
                  </span>
                </td>
                <td className="whitespace-nowrap py-2 pl-3 text-right text-text">{f.weight(item.quantity_grams)}</td>
                <td className="whitespace-nowrap py-2 pl-3 text-right text-text">{rupees(item.line_total_paise)}</td>
              </tr>
            ))}
          </tbody>
        </table>

        <dl className="tabular mt-2 grid grid-cols-[1fr_auto] gap-y-1 border-t border-border pt-3 text-sm">
          <dt className="text-text-secondary">{t.fish}</dt>
          <dd className="text-right text-text">{rupees(order.subtotal_paise)}</dd>
          {order.cutting_paise > 0 ? (
            <>
              <dt className="text-text-secondary">{t.cutting}</dt>
              <dd className="text-right text-text">{rupees(order.cutting_paise)}</dd>
            </>
          ) : null}
          <dt className="text-text-secondary">{t.delivery}</dt>
          <dd className="text-right text-text">{order.delivery_fee_paise === 0 ? t.free : rupees(order.delivery_fee_paise)}</dd>
          {order.discount_paise > 0 ? (
            <>
              <dt className="text-text-secondary">{t.discount}</dt>
              <dd className="text-right text-text">−{rupees(order.discount_paise)}</dd>
            </>
          ) : null}
          <dt className="mt-1 border-t border-border pt-2 text-base font-heading text-text">{t.total}</dt>
          <dd className="mt-1 border-t border-border pt-2 text-right text-xl font-heading text-text">{rupees(order.total_paise)}</dd>
          <dt className="mt-2 text-text-secondary">{t.payment}</dt>
          <dd className="mt-2 text-right text-text">
            {t.cash}
            {" · "}
            {order.payment_status === "void"
              ? t.nothingDue
              : order.cash
                ? order.cash.collected_paise === order.cash.due_paise
                  ? t.paid
                  : t.partPaid(rupees(order.cash.collected_paise))
                : order.status === "delivered"
                  ? t.unrecorded
                  : t.due}
          </dd>
        </dl>

        <p className="mt-5 text-xs text-text-secondary">{t.note}</p>
      </article>

      <Button variant="secondary" fullWidth className="mt-4 print:hidden" onClick={() => window.print()}>
        <Printer aria-hidden="true" />
        {t.print}
      </Button>
    </>
  );
}

export { ReceiptScreen };
