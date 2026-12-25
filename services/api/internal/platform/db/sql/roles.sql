-- The roles the application connects as. Run once per database server, by a
-- role that may create roles:
--
--     api db-roles | psql "$OWNER_URL"
--
-- then give each role a way to sign in that is not written down here:
--
--     ALTER ROLE maach_app    PASSWORD '...';
--     ALTER ROLE maach_browse PASSWORD '...';
--
-- It may be run again at any time; it changes nothing that is already so.
--
-- Two roles, because the two lanes of the application promise different
-- things. maach_app reads and writes rows and can do nothing to the schema:
-- an injection that reached it could not drop a table. maach_browse serves
-- public browsing and cannot write at all.
--
-- The three settings are the ones internal/platform/db relies on. Connected
-- directly the application also asks for them itself; behind a pooler in
-- transaction mode it cannot, so here is where they come from, and the
-- application refuses to start if it does not find them in force.

DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'maach_app') THEN
        CREATE ROLE maach_app LOGIN;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'maach_browse') THEN
        CREATE ROLE maach_browse LOGIN;
    END IF;
END
$$;

ALTER ROLE maach_app SET statement_timeout = '5s';
ALTER ROLE maach_app SET plan_cache_mode = 'force_custom_plan';

ALTER ROLE maach_browse SET statement_timeout = '5s';
ALTER ROLE maach_browse SET plan_cache_mode = 'force_custom_plan';
ALTER ROLE maach_browse SET default_transaction_read_only = on;
