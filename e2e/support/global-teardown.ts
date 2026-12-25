import { removeSeededSignIns } from "./accounts";
import { closeDatabase, sql } from "./db";
import { restoreShops } from "./demo";

export default async function globalTeardown(): Promise<void> {
  try {
    const began = await restoreShops();
    if (began) await removeSeededSignIns(began);
    // Every test removes the people it made. If one did not, say so: on a
    // developer's machine they would otherwise sit in the database unnoticed.
    const [left] = await sql<{ people: string }>("SELECT count(*) AS people FROM users WHERE phone LIKE '+9198123%'");
    if (left && Number(left.people) > 0) {
      console.warn(`e2e: ${left.people} test account(s) with a +9198123 number are still in the database.`);
    }
  } finally {
    await closeDatabase();
  }
}
