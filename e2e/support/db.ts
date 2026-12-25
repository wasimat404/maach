import pg from "pg";
import { DATABASE_URL } from "./env";

// One small pool for each process that needs the database: the test worker,
// and Playwright's own process for the set-up and tear-down of a run.
let pool: pg.Pool | undefined;

function connected(): pg.Pool {
  pool ??= new pg.Pool({ connectionString: DATABASE_URL, max: 2 });
  return pool;
}

/** Runs one statement and returns its rows. */
export async function sql<Row extends pg.QueryResultRow = pg.QueryResultRow>(text: string, values: unknown[] = []): Promise<Row[]> {
  return (await connected().query<Row>(text, values)).rows;
}

/** Runs work inside one transaction: all of it happens, or none. */
export async function transaction<T>(work: (run: typeof sql) => Promise<T>): Promise<T> {
  const client = await connected().connect();
  const run = (async (text: string, values: unknown[] = []) => (await client.query(text, values)).rows) as typeof sql;
  try {
    await client.query("BEGIN");
    const result = await work(run);
    await client.query("COMMIT");
    return result;
  } catch (err) {
    await client.query("ROLLBACK");
    throw err;
  } finally {
    client.release();
  }
}

export async function closeDatabase(): Promise<void> {
  await pool?.end();
  pool = undefined;
}
