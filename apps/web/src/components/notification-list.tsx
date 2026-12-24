"use client";

import * as React from "react";
import { usePathname, useRouter } from "next/navigation";
import { Bell } from "lucide-react";
import type { Schemas } from "@maach/api-client";

import { ListSkeleton } from "@/components/list-skeleton";
import { TopBar } from "@/components/top-bar";
import { Button } from "@/components/ui/button";
import { Card, CardLink } from "@/components/ui/card";
import { api, describeError } from "@/lib/api";
import { useAgainWhenOnline } from "@/lib/connection";
import type { Language } from "@/lib/i18n/languages";
import { useFormat, useLanguage, useT } from "@/lib/i18n/provider";
import { stagger } from "@/lib/motion";
import { useSession } from "@/lib/use-session";
import { cn } from "@/lib/utils";
import type { Messages } from "@/messages";

type Notification = Schemas["Notification"];
type Notices = Messages["notifications"]["notices"];
/**
 * One kind of notification: its title and its body, each made from the
 * order's number. A kind whose body is somebody's own words (the answer to a
 * report) has none here, and is shown as it was written.
 */
interface Notice {
  title: (number: string) => string;
  body: ((number: string) => string) | null;
}

type Listing =
  | { status: "loading" }
  | { status: "failed"; message: string }
  | { status: "ready"; items: Notification[]; nextCursor: string | null; loadingMore: boolean };

/**
 * The words of a notification. The API wrote its title and body in English
 * when the thing happened, and English shows them as they are. The other
 * languages have their own for each kind the app knows, built from the
 * order's number; a kind added since is shown in the API's words.
 */
function wordsOf(
  item: Notification,
  language: Language,
  notices: Notices,
  regular: Messages["regular"],
): { title: string; body: string } {
  const { audience, order_number: number } = item.data;
  // A regular order's two notices are made from other things: the order that
  // was placed, or the reason none was.
  if (language !== "en" && item.kind === "regular_order_placed" && number) {
    return { title: regular.notices.placedTitle, body: regular.notices.placedBody(number) };
  }
  if (language !== "en" && item.kind === "regular_order_skipped" && item.data.reason) {
    return { title: regular.notices.skippedTitle, body: regular.notices.skippedBody(regular.reasons[item.data.reason]) };
  }
  if (language !== "en" && audience && number && Object.hasOwn(notices, audience)) {
    const written: Record<string, Notice> = notices[audience];
    const notice = Object.hasOwn(written, item.kind) ? written[item.kind] : undefined;
    if (notice) {
      return { title: notice.title(number), body: notice.body ? notice.body(number) : item.body };
    }
  }
  return { title: item.title, body: item.body };
}

/**
 * Where a notification leads: the order it is about, on the screen of the
 * side it was written for, or the regular orders for a day that was not
 * placed. A shopkeeper who also buys has both kinds in one inbox, and each
 * opens in its own app. Null for one that is about nothing that can be opened.
 */
function whereTo(item: Notification): string | null {
  const { audience, order_id: orderId, regular_order_id: regularId } = item.data;
  if (audience === "store") {
    return orderId ? `/vendor/orders/${orderId}` : null;
  }
  if (audience === "customer") {
    return orderId ? `/orders/${orderId}` : regularId ? "/account/regular" : null;
  }
  return null;
}

interface NotificationListProps {
  /** Where the back chevron leads, and what a screen reader calls it. */
  back: { href: string; label: string };
  /**
   * Where someone who is signed out is sent to sign in. The shop's app leaves
   * this out: its own gate has already seen to that.
   */
  signInAt?: string;
}

/**
 * What someone has been told, newest first, in the customers' app and in the
 * shop's. Opening the screen marks what it shows as read, up to the newest
 * notification on it: one that arrives a moment later is still new the next
 * time.
 */
function NotificationList({ back, signInAt }: NotificationListProps) {
  const session = useSession();
  const router = useRouter();
  const pathname = usePathname();
  const words = useT();
  const t = words.notifications;
  const errors = words.errors;
  const f = useFormat();
  const { language } = useLanguage();
  const [listing, setListing] = React.useState<Listing>({ status: "loading" });

  React.useEffect(() => {
    if (session.status === "signed-out" && signInAt) {
      router.replace(`${signInAt}?next=${encodeURIComponent(pathname)}`);
    }
  }, [session.status, router, pathname, signInAt]);

  const load = React.useCallback(async (cursor: string | null, shown: Notification[]) => {
    setListing(cursor ? { status: "ready", items: shown, nextCursor: cursor, loadingMore: true } : { status: "loading" });
    try {
      const { data, error, response } = await api.GET("/v1/me/notifications", {
        params: { query: { cursor: cursor ?? undefined } },
      });
      if (!data) {
        setListing({ status: "failed", message: describeError(error, response, errors) });
        return;
      }
      setListing({ status: "ready", items: [...shown, ...data.items], nextCursor: data.next_cursor, loadingMore: false });
      // The first page holds the newest; everything up to it has now been seen.
      const newest = data.items[0];
      if (!cursor && newest && data.unread_count > 0) {
        void api.POST("/v1/me/notifications/read", { body: { up_to: newest.created_at } }).catch(() => undefined);
      }
    } catch {
      setListing({ status: "failed", message: errors.network });
    }
  }, [errors]);

  const signedIn = session.status === "signed-in";
  React.useEffect(() => {
    if (signedIn) {
      void load(null, []);
    }
  }, [signedIn, load]);
  useAgainWhenOnline(signedIn && listing.status === "failed", () => void load(null, []));

  return (
    <main className="pb-10">
      <TopBar title={t.title} back={back} />

      <div className="px-gutter pt-5">
        {!signedIn || listing.status === "loading" ? <ListSkeleton label={words.chrome.loading} /> : null}

        {signedIn && listing.status === "failed" ? (
          <div>
            <p role="alert" className="rounded-card bg-danger-soft p-4 text-sm text-danger">
              {listing.message}
            </p>
            <Button variant="secondary" className="mt-4" onClick={() => void load(null, [])}>
              {words.chrome.tryAgain}
            </Button>
          </div>
        ) : null}

        {signedIn && listing.status === "ready" ? (
          listing.items.length === 0 ? (
            <div className="flex animate-rise flex-col items-center pt-11 text-center">
              <span className="flex size-20 items-center justify-center rounded-chip bg-primary-soft text-primary">
                <Bell className="size-9" aria-hidden="true" />
              </span>
              <p className="mt-6 max-w-[28ch] text-sm text-text-secondary">
                {t.empty}
              </p>
            </div>
          ) : (
            <>
              <ul className="grid gap-card-gap">
                {listing.items.map((item, index) => {
                  const unread = item.read_at === null;
                  const href = whereTo(item);
                  const tint = cn(unread && "border-primary/40 bg-primary-soft");
                  const said = wordsOf(item, language, t.notices, words.regular);
                  const body = (
                    <>
                      <div className="flex items-start justify-between gap-3">
                        <h2 className="flex items-center gap-2 font-heading text-text">
                          {unread ? (
                            <span className="size-2 shrink-0 rounded-chip bg-primary" aria-hidden="true" />
                          ) : null}
                          {said.title}
                          {unread ? <span className="sr-only"> {t.isNew}</span> : null}
                        </h2>
                        <span className="tabular shrink-0 text-sm text-text-secondary">{f.dateTime(item.created_at)}</span>
                      </div>
                      <p className="mt-1 text-sm text-text-secondary">{said.body}</p>
                    </>
                  );
                  return (
                    <li key={item.id} className="animate-rise" style={stagger(index)}>
                      {href ? (
                        <CardLink href={href} className={tint}>
                          {body}
                        </CardLink>
                      ) : (
                        <Card elevation="raised" className={tint}>
                          {body}
                        </Card>
                      )}
                    </li>
                  );
                })}
              </ul>
              {listing.nextCursor ? (
                <Button
                  variant="secondary"
                  fullWidth
                  className="mt-4"
                  disabled={listing.loadingMore}
                  onClick={() => void load(listing.nextCursor, listing.items)}
                >
                  {listing.loadingMore ? words.chrome.loading : t.showOlder}
                </Button>
              ) : null}
            </>
          )
        ) : null}
      </div>
    </main>
  );
}

export { NotificationList };
