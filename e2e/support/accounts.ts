import { randomInt } from "node:crypto";
import { sql, transaction } from "./db";
import { ADMIN_PHONE, KYC_BUCKET, MEDIA_BUCKET, OWNER_PHONE, S3 } from "./env";

/** A phone number nobody has: what a test signs in with. */
export interface Phone {
  /** As the API takes it: +919812312345. */
  e164: string;
  /** As a person types it into the sign-in form: 9812312345. */
  national: string;
}

const issued = new Set<string>();

/**
 * A number of the test's own. Each run draws new ones, so a run cannot trip
 * over what an earlier one left, and two runs against one database do not
 * meet. They all begin 98123, which no seeded account does.
 */
export function newPhone(): Phone {
  for (;;) {
    const national = "98123" + String(randomInt(0, 100_000)).padStart(5, "0");
    if (issued.has(national)) continue;
    issued.add(national);
    return { e164: "+91" + national, national };
  }
}

/**
 * Removes the accounts with these numbers and everything they made: orders
 * with their reviews, problem reports and the notices the shop got about
 * them, regular orders, addresses, saved fish and shops, and any shop they
 * registered, with its documents. Photographs and documents are taken out of
 * the buckets as well. Numbers that never signed in are passed over.
 */
export async function removeAccounts(phones: string[]): Promise<void> {
  if (phones.length === 0) return;
  const objects = await transaction(async (run) => {
    const users = (await run<{ id: string }>("SELECT id FROM users WHERE phone = ANY($1)", [phones])).map((u) => u.id);
    if (users.length === 0) return [];
    const orders = (await run<{ id: string }>("SELECT id FROM orders WHERE customer_id = ANY($1)", [users])).map((o) => o.id);
    const shops = (await run<{ id: string }>("SELECT id FROM vendors WHERE owner_user_id = ANY($1)", [users])).map((v) => v.id);

    const media = await run<{ key: string }>(
      `SELECT p.key FROM review_photos p JOIN reviews r ON r.id = p.review_id WHERE r.customer_id = ANY($1)
       UNION ALL
       SELECT p.key FROM order_issue_photos p JOIN order_issues i ON i.id = p.issue_id WHERE i.customer_id = ANY($1)`,
      [users],
    );
    const documents = await run<{ key: string }>("SELECT s3_key AS key FROM vendor_documents WHERE vendor_id = ANY($1)", [shops]);

    // The shop's owner and the admin were told about these orders; those notices go with them.
    await run("DELETE FROM notifications WHERE user_id = ANY($1) OR data ->> 'order_id' = ANY($2)", [users, orders]);
    await run("DELETE FROM regular_orders WHERE customer_id = ANY($1)", [users]);
    await run("DELETE FROM reviews WHERE customer_id = ANY($1)", [users]);
    await run("DELETE FROM order_issues WHERE customer_id = ANY($1)", [users]);
    await run("DELETE FROM order_events WHERE order_id = ANY($1)", [orders]);
    await run("DELETE FROM order_items WHERE order_id = ANY($1)", [orders]);
    await run("DELETE FROM orders WHERE id = ANY($1)", [orders]);
    await run("DELETE FROM vendor_documents WHERE vendor_id = ANY($1)", [shops]);
    await run("DELETE FROM vendor_items WHERE vendor_id = ANY($1)", [shops]);
    await run("DELETE FROM vendors WHERE id = ANY($1)", [shops]);
    // Sessions, addresses, saved fish and shops, and push subscriptions go with the account.
    await run("DELETE FROM users WHERE id = ANY($1)", [users]);

    return [...media.map((m) => `${MEDIA_BUCKET}/${m.key}`), ...documents.map((d) => `${KYC_BUCKET}/${d.key}`)];
  });
  // A photograph that cannot be removed is no reason to fail a test that passed.
  await Promise.all(objects.map((object) => fetch(`${S3}/${object}`, { method: "DELETE" }).catch(() => undefined)));
}

/**
 * The seeded admin and shop owner are not the suite's to remove, but it
 * signs in as each of them a dozen times a run, and every sign-in is a row
 * in sessions. Those rows are the suite's: made since the run began, by
 * Node or by headless Chromium. A person signed in as either in a browser
 * of their own is left alone.
 */
export async function removeSeededSignIns(since: string): Promise<void> {
  await sql(
    `DELETE FROM sessions s USING users u
      WHERE u.id = s.user_id AND u.phone = ANY($1) AND s.created_at >= $2::timestamptz
        AND (s.user_agent = 'node' OR s.user_agent LIKE '%HeadlessChrome%')`,
    [[ADMIN_PHONE, OWNER_PHONE], since],
  );
}
