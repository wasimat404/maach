-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- The text a fish is searched by: every localised name plus its aliases, in
-- lower case. It is a function because a generated column needs an immutable
-- expression and array_to_string is only marked stable.
--
-- Generated columns are computed before CHECK constraints run, so this must
-- not raise on names that are not an object: it returns what it can and lets
-- the constraint on fish.names reject the row with a meaningful error.
-- +goose StatementBegin
CREATE FUNCTION fish_search_text(names jsonb, aliases text[]) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT lower(
        CASE WHEN jsonb_typeof(names) = 'object'
             THEN coalesce((SELECT string_agg(value, ' ') FROM jsonb_each_text(names)), '')
             ELSE ''
        END
        || ' ' || array_to_string(aliases, ' ')
    );
$$;
-- +goose StatementEnd

-- The global catalogue. A store does not invent fish: it lists catalogue entries
-- with its own price and stock (vendor_items), which is what lets a customer
-- search "ilish" across every store that delivers to them.
CREATE TABLE fish (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug              text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    -- Display names keyed by locale, for example {"en": "Rohu", "bn": "রুই"}.
    -- English is the fallback every client can rely on.
    names             jsonb NOT NULL
                      CHECK (jsonb_typeof(names) = 'object' AND btrim(coalesce(names ->> 'en', '')) <> ''),
    -- Other spellings and trade names people type: "hilsa", "elish", "rui".
    aliases           text[] NOT NULL DEFAULT '{}',
    category          text NOT NULL
                      CHECK (category IN ('freshwater', 'sea', 'prawn', 'crab', 'dried')),
    default_image_key text,
    -- Inactive fish stay in the table because order history refers to them, but
    -- they are not offered to vendors or shown to customers.
    is_active         boolean NOT NULL DEFAULT true,
    search_text       text NOT NULL GENERATED ALWAYS AS (fish_search_text(names, aliases)) STORED,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX fish_search_trgm ON fish USING gin (search_text gin_trgm_ops);

CREATE TRIGGER fish_set_updated_at
    BEFORE UPDATE ON fish
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- How a fish can be prepared. The codes are referenced from application code
-- and from order history, so rows are added by migration, never by an API.
CREATE TABLE cut_types (
    code       text PRIMARY KEY CHECK (code ~ '^[a-z]+(_[a-z]+)*$'),
    names      jsonb NOT NULL
               CHECK (jsonb_typeof(names) = 'object' AND btrim(coalesce(names ->> 'en', '')) <> ''),
    sort       integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER cut_types_set_updated_at
    BEFORE UPDATE ON cut_types
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO cut_types (code, names, sort) VALUES
    ('whole',       '{"en": "Whole",       "bn": "গোটা"}',         10),
    ('cleaned',     '{"en": "Cleaned",     "bn": "পরিষ্কার করা"}',  20),
    ('bengali_cut', '{"en": "Bengali cut", "bn": "বাঙালি কাট"}',   30),
    ('curry_cut',   '{"en": "Curry cut",   "bn": "কারি কাট"}',     40),
    ('steaks',      '{"en": "Steaks",      "bn": "স্টেক"}',         50),
    ('fillet',      '{"en": "Fillet",      "bn": "ফিলে"}',         60);

-- +goose Down
DROP TABLE cut_types;
DROP TABLE fish;
DROP FUNCTION fish_search_text(jsonb, text[]);
DROP EXTENSION pg_trgm;
