-- Run before a load test, against the database the test will run on: it
-- writes down what every listing holds, so that load/integrity.sql can say
-- afterwards whether stock was conserved.
--
--   psql "$DATABASE_URL" -f load/baseline.sql
--
-- flash-sale.js sets one listing's stock itself when it starts. Say so here,
-- and the baseline records that figure for that listing instead:
--
--   psql "$DATABASE_URL" -v item="'<listing id>'" -v grams=40000 -f load/baseline.sql
--
-- It keeps its notes in a table of its own, load_stock_baseline, and replaces
-- the notes of the run before.

\set ON_ERROR_STOP on

DROP TABLE IF EXISTS load_stock_baseline;
CREATE TABLE load_stock_baseline AS
SELECT id, stock_grams, now() AS taken_at FROM vendor_items;

\if :{?item}
UPDATE load_stock_baseline SET stock_grams = :grams WHERE id = :item::uuid;
\endif

SELECT count(*) AS listings_noted, min(taken_at) AS taken_at FROM load_stock_baseline;
