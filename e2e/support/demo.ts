import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import { sql, transaction } from "./db";
import type { Json } from "./api";
import { API, AT_GARIAHAT } from "./env";

// Every walkthrough orders from, or looks at, the two demo shops that deliver
// to Gariahat. They were written against a database seeded some days before
// and looked after by hand, and they take for granted:
//
//   - both shops are open. Their real hours are 06:00 to 21:00 and 06:00 to
//     13:00, so by the clock that is true for seven hours of the day;
//   - today's deals are running and this morning's catch is marked fresh,
//     which is true only on a day `api seed-demo` has been run;
//   - nothing is "new": a listing counts as new for a week, so on a database
//     seeded a minute ago, as in CI, every listing is;
//   - the stock, delivery terms and cuts are as the seed made them, whatever
//     the last spec did to them.
//
// None of that can be relied on, so it is put in place here, in the database,
// before each test: the same morning at the same two stalls, at any hour of
// any day. A run begins by recording how the two shops stand and ends by
// putting them back.

export const GARIAHAT_FISH_CENTRE = "gariahat-fish-centre";
export const LAKE_MARKET = "lake-market-machher-dokan";
const SHOPS = [GARIAHAT_FISH_CENTRE, LAKE_MARKET];

// What services/api/cmd/api/seed.go gives the two shops. `closes` is the hour
// the shop really shuts, which is when a day's deal ends.
const SEEDED: Record<string, { closes: number; deals: Record<string, number>; fresh: string[] }> = {
  [GARIAHAT_FISH_CENTRE]: { closes: 21, deals: { pabda: 15, "golda-chingri": 10 }, fresh: ["ilish", "pabda", "tiger-prawn"] },
  [LAKE_MARKET]: { closes: 13, deals: { katla: 10 }, fresh: ["ilish", "koi"] },
};
// Gariahat Fish Centre's stock, in grams. Several checks count on these: a
// cart of 6.25 kg of ilish is more than the shop has only because it has 6.
const GARIAHAT_STOCK: Record<string, number> = {
  rohu: 25000, katla: 20000, ilish: 6000, pabda: 8000, tangra: 5000, parshe: 7000,
  koi: 4000, bhetki: 12000, pomfret: 6000, "tiger-prawn": 5000, "golda-chingri": 4000, crab: 6000,
};

const IST_OFFSET_MS = 5.5 * 60 * 60 * 1000;

// --- how the shops stood before the run --------------------------------------------------

interface Snapshot {
  /** When the run began, by the database's clock. */
  started_at: string;
  vendors: { id: string; min_order_paise: number; delivery_fee_paise: number; free_delivery_above_paise: number | null; accepting_orders: boolean; vacation_mode: boolean; typical_delivery_minutes: number | null; typical_delivery_as_of: string | null }[];
  hours: { vendor_id: string; weekday: number; opens: string | null; closes: string | null; closed: boolean }[];
  items: { id: string; stock_grams: number; status: string; deal_price_per_kg_paise: number | null; deal_ends_at: string | null; stocked_at: string | null; created_at: string }[];
  cuts: { vendor_item_id: string; cut_code: string; surcharge_per_kg_paise: number; after_cut_min_percent: number | null; after_cut_max_percent: number | null; pieces_per_kg_min: number | null; pieces_per_kg_max: number | null }[];
}

const SNAPSHOT_FILE = path.join(import.meta.dirname, "..", ".run", "demo-shops.json");

/**
 * Records the two shops as they are, for restoreShops to put back. If the
 * record of an earlier run is still there, that run was stopped before it
 * could tidy up: its record is the one that says how things stood, and is kept.
 */
export async function rememberShops(): Promise<void> {
  if (existsSync(SNAPSHOT_FILE)) return;
  const found = await sql<{ slug: string }>("SELECT slug FROM vendors WHERE slug = ANY($1) AND status = 'approved'", [SHOPS]);
  if (found.length !== SHOPS.length) {
    throw new Error(`the demo shops are not in the database (found: ${found.map((f) => f.slug).join(", ") || "none"}). Run \`make seed\` first.`);
  }
  // Times are kept as the text Postgres prints, so they go back exactly as they were.
  const snapshot: Snapshot = {
    started_at: (await sql<{ now: string }>("SELECT now()::text AS now"))[0]!.now,
    vendors: await sql(
      `SELECT id, min_order_paise, delivery_fee_paise, free_delivery_above_paise, accepting_orders, vacation_mode,
              typical_delivery_minutes, typical_delivery_as_of::text
         FROM vendors WHERE slug = ANY($1)`, [SHOPS]),
    hours: await sql(
      `SELECT h.vendor_id, h.weekday, h.opens::text, h.closes::text, h.closed
         FROM vendor_hours h JOIN vendors v ON v.id = h.vendor_id WHERE v.slug = ANY($1)`, [SHOPS]),
    items: await sql(
      `SELECT i.id, i.stock_grams, i.status, i.deal_price_per_kg_paise, i.deal_ends_at::text, i.stocked_at::text, i.created_at::text
         FROM vendor_items i JOIN vendors v ON v.id = i.vendor_id WHERE v.slug = ANY($1) AND i.deleted_at IS NULL`, [SHOPS]),
    cuts: await sql(
      `SELECT c.vendor_item_id, c.cut_code, c.surcharge_per_kg_paise, c.after_cut_min_percent, c.after_cut_max_percent,
              c.pieces_per_kg_min, c.pieces_per_kg_max
         FROM vendor_item_cuts c JOIN vendor_items i ON i.id = c.vendor_item_id JOIN vendors v ON v.id = i.vendor_id
        WHERE v.slug = ANY($1) AND i.deleted_at IS NULL`, [SHOPS]),
  };
  mkdirSync(path.dirname(SNAPSHOT_FILE), { recursive: true });
  writeFileSync(SNAPSHOT_FILE, JSON.stringify(snapshot));
}

function remembered(): Snapshot {
  return JSON.parse(readFileSync(SNAPSHOT_FILE, "utf8")) as Snapshot;
}

/** Puts back how each listing is cut and what its cuts leave. */
async function restoreCuts(run: typeof sql, snapshot: Snapshot): Promise<void> {
  const items = snapshot.items.map((i) => i.id);
  await run(
    `DELETE FROM vendor_item_cuts c WHERE c.vendor_item_id = ANY($1)
        AND NOT EXISTS (SELECT 1 FROM jsonb_to_recordset($2::jsonb) AS s(vendor_item_id uuid, cut_code text)
                         WHERE s.vendor_item_id = c.vendor_item_id AND s.cut_code = c.cut_code)`,
    [items, JSON.stringify(snapshot.cuts)],
  );
  await run(
    `INSERT INTO vendor_item_cuts (vendor_item_id, cut_code, surcharge_per_kg_paise, after_cut_min_percent, after_cut_max_percent, pieces_per_kg_min, pieces_per_kg_max)
     SELECT s.vendor_item_id, s.cut_code, s.surcharge_per_kg_paise, s.after_cut_min_percent, s.after_cut_max_percent, s.pieces_per_kg_min, s.pieces_per_kg_max
       FROM jsonb_to_recordset($1::jsonb) AS s(vendor_item_id uuid, cut_code text, surcharge_per_kg_paise integer,
            after_cut_min_percent smallint, after_cut_max_percent smallint, pieces_per_kg_min smallint, pieces_per_kg_max smallint)
     ON CONFLICT (vendor_item_id, cut_code) DO UPDATE
        SET surcharge_per_kg_paise = excluded.surcharge_per_kg_paise,
            after_cut_min_percent = excluded.after_cut_min_percent, after_cut_max_percent = excluded.after_cut_max_percent,
            pieces_per_kg_min = excluded.pieces_per_kg_min, pieces_per_kg_max = excluded.pieces_per_kg_max
      WHERE (vendor_item_cuts.surcharge_per_kg_paise, vendor_item_cuts.after_cut_min_percent, vendor_item_cuts.after_cut_max_percent,
             vendor_item_cuts.pieces_per_kg_min, vendor_item_cuts.pieces_per_kg_max)
            IS DISTINCT FROM
            (excluded.surcharge_per_kg_paise, excluded.after_cut_min_percent, excluded.after_cut_max_percent,
             excluded.pieces_per_kg_min, excluded.pieces_per_kg_max)`,
    [JSON.stringify(snapshot.cuts)],
  );
}

/** A shop's rating is kept beside the shop; this makes it agree with the reviews that exist. */
async function recountRatings(run: typeof sql): Promise<void> {
  await run(
    `UPDATE vendors v SET rating_avg = r.average, rating_count = r.reviews
       FROM (SELECT v2.id, round(avg(rv.rating), 2) AS average, count(rv.id)::integer AS reviews
               FROM vendors v2 LEFT JOIN reviews rv ON rv.vendor_id = v2.id AND rv.hidden_at IS NULL
              WHERE v2.slug = ANY($1) GROUP BY v2.id) r
      WHERE r.id = v.id AND (v.rating_avg, v.rating_count) IS DISTINCT FROM (r.average, r.reviews)`,
    [SHOPS],
  );
}

/**
 * Puts the two shops back as rememberShops found them, and forgets the
 * record. Returns when the run began, for clearing up what is known only by
 * its date.
 */
export async function restoreShops(): Promise<string | undefined> {
  if (!existsSync(SNAPSHOT_FILE)) return undefined;
  const snapshot = remembered();
  await transaction(async (run) => {
    await run(
      `UPDATE vendors v SET min_order_paise = s.min_order_paise, delivery_fee_paise = s.delivery_fee_paise,
              free_delivery_above_paise = s.free_delivery_above_paise, accepting_orders = s.accepting_orders,
              vacation_mode = s.vacation_mode, typical_delivery_minutes = s.typical_delivery_minutes,
              typical_delivery_as_of = s.typical_delivery_as_of
         FROM jsonb_to_recordset($1::jsonb) AS s(id uuid, min_order_paise integer, delivery_fee_paise integer,
              free_delivery_above_paise integer, accepting_orders boolean, vacation_mode boolean,
              typical_delivery_minutes smallint, typical_delivery_as_of timestamptz)
        WHERE v.id = s.id`,
      [JSON.stringify(snapshot.vendors)],
    );
    await run(
      `INSERT INTO vendor_hours (vendor_id, weekday, opens, closes, closed)
       SELECT s.vendor_id, s.weekday, s.opens, s.closes, s.closed
         FROM jsonb_to_recordset($1::jsonb) AS s(vendor_id uuid, weekday smallint, opens time, closes time, closed boolean)
       ON CONFLICT (vendor_id, weekday) DO UPDATE SET opens = excluded.opens, closes = excluded.closes, closed = excluded.closed`,
      [JSON.stringify(snapshot.hours)],
    );
    await run(
      `UPDATE vendor_items i SET stock_grams = s.stock_grams, status = s.status, deal_price_per_kg_paise = s.deal_price_per_kg_paise,
              deal_ends_at = s.deal_ends_at, stocked_at = s.stocked_at, created_at = s.created_at
         FROM jsonb_to_recordset($1::jsonb) AS s(id uuid, stock_grams integer, status text, deal_price_per_kg_paise integer,
              deal_ends_at timestamptz, stocked_at timestamptz, created_at timestamptz)
        WHERE i.id = s.id`,
      [JSON.stringify(snapshot.items)],
    );
    await restoreCuts(run, snapshot);
    await recountRatings(run);
  });
  rmSync(SNAPSHOT_FILE);
  return snapshot.started_at;
}

// --- the morning every test starts from ----------------------------------------------------

/**
 * When a deal set this moment ends: at the shop's closing time today, or
 * tomorrow's if today's is under an hour off or past. It is the seed's rule,
 * and it is why a deal reads "until 9:00 pm" by day and "until tomorrow,
 * 9:00 pm" late in the evening.
 */
function dealEnds(closesAtHour: number, now = new Date()): Date {
  const local = new Date(now.getTime() + IST_OFFSET_MS);
  const midnight = Date.UTC(local.getUTCFullYear(), local.getUTCMonth(), local.getUTCDate()) - IST_OFFSET_MS;
  const today = new Date(midnight + closesAtHour * 60 * 60 * 1000);
  return today.getTime() - now.getTime() < 60 * 60 * 1000 ? new Date(today.getTime() + 24 * 60 * 60 * 1000) : today;
}

/**
 * Sets the two shops up as the walkthroughs expect to find them. Run before
 * every test: it undoes whatever the last one changed, and costs nothing
 * when nothing has.
 */
export async function demoDay(): Promise<void> {
  const snapshot = remembered();
  await transaction(async (run) => {
    // Open all day. An open day cannot run past midnight, so a minute to is the latest a shop can close.
    await run(
      `UPDATE vendor_hours h SET opens = '00:00', closes = '23:59', closed = false
         FROM vendors v
        WHERE v.id = h.vendor_id AND v.slug = ANY($1) AND (h.opens, h.closes, h.closed) IS DISTINCT FROM ('00:00'::time, '23:59'::time, false)`,
      [SHOPS],
    );
    await run(
      `UPDATE vendors SET min_order_paise = 0, delivery_fee_paise = 0, free_delivery_above_paise = NULL, accepting_orders = true,
              vacation_mode = false, typical_delivery_minutes = NULL, typical_delivery_as_of = NULL
        WHERE slug = ANY($1)
          AND (min_order_paise, delivery_fee_paise, free_delivery_above_paise, accepting_orders, vacation_mode, typical_delivery_minutes)
              IS DISTINCT FROM (0, 0, NULL::integer, true, false, NULL::smallint)`,
      [SHOPS],
    );
    await recountRatings(run);
    await restoreCuts(run, snapshot);

    await run(
      `UPDATE vendor_items i SET stock_grams = s.grams, status = 'in_stock'
         FROM (SELECT key AS slug, value::integer AS grams FROM jsonb_each_text($2::jsonb)) s, fish f, vendors v
        WHERE f.slug = s.slug AND i.fish_id = f.id AND v.id = i.vendor_id AND v.slug = $1 AND i.deleted_at IS NULL
          AND (i.stock_grams, i.status) IS DISTINCT FROM (s.grams, 'in_stock')`,
      [GARIAHAT_FISH_CENTRE, JSON.stringify(GARIAHAT_STOCK)],
    );

    for (const slug of SHOPS) {
      const seeded = SEEDED[slug]!;
      // Listed long enough ago not to be new, in the order they were listed.
      await run(
        `UPDATE vendor_items i SET created_at = i.created_at - interval '30 days'
           FROM vendors v WHERE v.id = i.vendor_id AND v.slug = $1 AND i.id = ANY($2) AND i.created_at > now() - interval '8 days'`,
        [slug, snapshot.items.map((i) => i.id)],
      );
      // This morning's catch came in today; nothing else did.
      await run(
        `UPDATE vendor_items i
            SET stocked_at = CASE WHEN f.slug = ANY($2) THEN now() END
           FROM fish f, vendors v
          WHERE f.id = i.fish_id AND v.id = i.vendor_id AND v.slug = $1 AND i.id = ANY($3)
            AND CASE WHEN f.slug = ANY($2)
                     THEN i.stocked_at IS NULL OR (i.stocked_at AT TIME ZONE 'Asia/Kolkata')::date <> (now() AT TIME ZONE 'Asia/Kolkata')::date
                     ELSE i.stocked_at IS NOT NULL END`,
        [slug, seeded.fresh, snapshot.items.map((i) => i.id)],
      );
      // Today's deals, to the rupee below as the seed chalks them up, until closing time; no other fish has one.
      await run(
        `UPDATE vendor_items i SET deal_price_per_kg_paise = d.price, deal_ends_at = d.ends
           FROM (SELECT listed.id,
                        listed.price_per_kg_paise * (100 - p.percent) / 100 / 100 * 100 AS price,
                        CASE WHEN p.percent IS NOT NULL THEN $3::timestamptz END AS ends
                   FROM vendor_items listed
                   JOIN fish f ON f.id = listed.fish_id
                   JOIN vendors v ON v.id = listed.vendor_id AND v.slug = $1
                   LEFT JOIN (SELECT key AS fish, value::integer AS percent FROM jsonb_each_text($2::jsonb)) p ON p.fish = f.slug
                  WHERE listed.id = ANY($4)) d
          WHERE i.id = d.id AND (i.deal_price_per_kg_paise, i.deal_ends_at) IS DISTINCT FROM (d.price, d.ends)`,
        [slug, JSON.stringify(seeded.deals), dealEnds(seeded.closes).toISOString(), snapshot.items.map((i) => i.id)],
      );
    }
  });
}

// --- waiting for the API to catch up ---------------------------------------------------------

// The API answers "which shops deliver here" and "what do they sell" from
// copies it keeps for up to thirty seconds, some of them in its own memory,
// and nothing outside it can tell it to drop them. So after the database has
// been changed behind its back (by demoDay, or by a spec's clean-up) the next
// test must not start until what the API says agrees with what the database
// holds. Usually it already does, and this returns at once.

/** One line for each thing a customer could be shown about the two shops. */
type Picture = string[];

async function inTheDatabase(): Promise<{ shops: Picture; items: Picture; onSale: Picture }> {
  const shops = await sql<{ line: string }>(
    `SELECT concat_ws('|', slug, min_order_paise, delivery_fee_paise, coalesce(free_delivery_above_paise::text, '-'), rating_count,
                      coalesce(typical_delivery_minutes::text, '-'), 'open') AS line
       FROM vendors WHERE slug = ANY($1) ORDER BY slug`, [SHOPS]);
  const items = await sql<{ line: string; on_sale: boolean }>(
    `SELECT concat_ws('|', v.slug, f.slug, i.price_per_kg_paise,
              coalesce(CASE WHEN i.deal_ends_at > now() THEN i.deal_price_per_kg_paise END::text, '-'),
              CASE WHEN i.status = 'in_stock' AND (i.stocked_at AT TIME ZONE 'Asia/Kolkata')::date = (now() AT TIME ZONE 'Asia/Kolkata')::date THEN 'fresh' ELSE '-' END,
              CASE WHEN i.created_at > now() - interval '7 days' THEN 'new' ELSE '-' END,
              CASE WHEN i.status = 'in_stock' THEN 'on sale' ELSE '-' END,
              (SELECT string_agg(concat_ws(':', c.cut_code, c.surcharge_per_kg_paise, coalesce(c.after_cut_min_percent::text, '-'), coalesce(c.after_cut_max_percent::text, '-'),
                                           coalesce(c.pieces_per_kg_min::text, '-'), coalesce(c.pieces_per_kg_max::text, '-')), ',' ORDER BY c.cut_code)
                 FROM vendor_item_cuts c WHERE c.vendor_item_id = i.id)) AS line,
            i.status = 'in_stock' AND f.is_active AS on_sale
       FROM vendor_items i JOIN fish f ON f.id = i.fish_id JOIN vendors v ON v.id = i.vendor_id
      WHERE v.slug = ANY($1) AND i.deleted_at IS NULL AND i.status <> 'hidden'
      ORDER BY 1`, [SHOPS]);
  return { shops: shops.map((s) => s.line), items: items.map((i) => i.line), onSale: items.filter((i) => i.on_sale).map((i) => i.line) };
}

const shopLine = (s: Json) =>
  [s.slug, s.min_order_paise, s.delivery_fee_paise, s.free_delivery_above_paise ?? "-", s.rating_count, s.usual_delivery_minutes ?? "-", s.open_now ? "open" : "closed"].join("|");
const itemLine = (slug: string, i: Json) =>
  [
    slug, i.fish.slug, i.price_per_kg_paise, i.deal?.price_per_kg_paise ?? "-", i.fresh_today ? "fresh" : "-", i.new ? "new" : "-", i.available ? "on sale" : "-",
    [...i.cuts]
      .sort((a: Json, b: Json) => (a.code < b.code ? -1 : 1))
      .map((c: Json) => [c.code, c.surcharge_per_kg_paise, c.after_cut_percent?.min ?? "-", c.after_cut_percent?.max ?? "-", c.pieces_per_kg?.min ?? "-", c.pieces_per_kg?.max ?? "-"].join(":"))
      .join(","),
  ].join("|");

async function fromTheApi(): Promise<{ nearby: Picture; pages: Picture; shopsOnPages: Picture; onSale: Picture }> {
  const get = async (p: string) => (await fetch(API + p)).json() as Promise<Json>;
  const nearby = ((await get(`/v1/vendors?${AT_GARIAHAT}`)).items as Json[]).map(shopLine).sort();
  const pages: Picture = [];
  const shopsOnPages: Picture = [];
  for (const slug of SHOPS) {
    const page = await get(`/v1/vendors/${slug}?${AT_GARIAHAT}&limit=100`);
    shopsOnPages.push(shopLine(page.shop));
    for (const item of page.items ?? []) pages.push(itemLine(slug, item));
  }
  const onSale = ((await get(`/v1/search?${AT_GARIAHAT}&limit=100`)).items as Json[]).map((o) => itemLine(o.shop.slug, o.item)).sort();
  return { nearby, pages: pages.sort(), shopsOnPages: shopsOnPages.sort(), onSale };
}

const differing = (a: Picture, b: Picture) => [...a.filter((l) => !b.includes(l)).map((l) => "+ " + l), ...b.filter((l) => !a.includes(l)).map((l) => "- " + l)];

/**
 * Waits until the API shows customers the two shops as the database has
 * them: the shops that deliver to Gariahat, each shop's page, and everything
 * on sale there. Gives up after a little longer than the API keeps a copy.
 */
export async function shopsAreAsTheDatabaseSays(timeoutMs = 45_000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const [truth, seen] = [await inTheDatabase(), await fromTheApi()];
    const off = [
      ...differing(seen.nearby, truth.shops).map((l) => "shops delivering to Gariahat: " + l),
      ...differing(seen.shopsOnPages, truth.shops).map((l) => "a shop's page: " + l),
      ...differing(seen.pages, [...truth.items].sort()).map((l) => "a shop's listings: " + l),
      ...differing(seen.onSale, [...truth.onSale].sort()).map((l) => "on sale near Gariahat: " + l),
    ];
    if (off.length === 0) return;
    if (Date.now() > deadline) {
      throw new Error("the API does not show the demo shops as the database has them (+ the API, - the database):\n  " + off.join("\n  "));
    }
    await new Promise((r) => setTimeout(r, 500));
  }
}

/**
 * Just before midnight in India the shops are shut for a minute (see demoDay)
 * and "today" becomes yesterday. A test that started then could meet either
 * half-way through, so it waits for the new day instead. `within` is how
 * long the test may run.
 */
export async function notAcrossMidnight(withinMs: number): Promise<void> {
  const local = new Date(Date.now() + IST_OFFSET_MS);
  const sinceMidnight = ((local.getUTCHours() * 60 + local.getUTCMinutes()) * 60 + local.getUTCSeconds()) * 1000;
  const untilMidnight = 24 * 60 * 60 * 1000 - sinceMidnight;
  // The last minute of the day is the one the shops are shut for.
  if (untilMidnight - 60_000 < withinMs) await new Promise((r) => setTimeout(r, untilMidnight + 2_000));
}

/**
 * Takes a fish a spec listed at a shop off it again, whether or not the spec
 * got as far as removing it itself. A listing somebody ordered from is left:
 * the order needs it.
 */
export async function removeListing(shop: string, fish: string): Promise<void> {
  await sql(
    `DELETE FROM vendor_items i USING fish f, vendors v
      WHERE f.id = i.fish_id AND f.slug = $2 AND v.id = i.vendor_id AND v.slug = $1
        AND NOT EXISTS (SELECT 1 FROM order_items o WHERE o.vendor_item_id = i.id)`,
    [shop, fish],
  );
}
