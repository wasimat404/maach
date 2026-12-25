-- What the application's roles may do in this database. Run in each database
-- the application uses, after its first migration, as the role that runs
-- migrations (the default privileges below apply to what that role creates
-- from then on, so later migrations need nothing more):
--
--     api db-roles | psql "$OWNER_URL"
--
-- prints and runs both this and the roles themselves.

GRANT USAGE ON SCHEMA public TO maach_app, maach_browse;

GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO maach_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO maach_app;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO maach_browse;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO maach_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO maach_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT ON TABLES TO maach_browse;

-- Which migrations have run is the migrating role's business alone.
REVOKE ALL ON goose_db_version FROM maach_app, maach_browse;
