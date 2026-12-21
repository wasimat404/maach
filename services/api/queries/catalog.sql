-- name: ListCutTypes :many
SELECT * FROM cut_types ORDER BY sort;

-- name: ListFish :many
-- Alphabetical by slug, keyset-paginated on the slug.
SELECT *
  FROM fish
 WHERE (@include_inactive::boolean OR is_active)
   AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
   AND slug > @after_slug
 ORDER BY slug
 LIMIT @page_limit;

-- name: SearchFish :many
-- Ranked matches for what someone typed. A fish qualifies if the text appears
-- in its names or aliases, or is close to one of their words, which is what
-- catches typos and loose transliteration ("ilsh", "pomfrt", "bombay duk").
--
-- Matches on a fish's own name outrank matches on an alias, so "rohu" puts
-- Rohu above Charapona (alias "baby rohu"):
--   0  a name is exactly the query
--   1  a name starts with it (search-as-you-type)
--   2  it appears somewhere in the names or aliases
--   3  it is only close to a word
-- Within a tier, closeness to the fish's own names counts before closeness to
-- an alias: "tangda" is one letter from both Tangra and "bangda" (an alias of
-- Mackerel), and Tangra should come first.
-- like_pattern and prefix_pattern are the query with LIKE wildcards escaped,
-- as %query% and query%.
SELECT *
  FROM fish
 WHERE (@include_inactive::boolean OR is_active)
   AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
   AND (search_text LIKE @like_pattern::text
        OR word_similarity(@query::text, search_text) >= @min_similarity::real)
 ORDER BY CASE
              WHEN EXISTS (SELECT 1 FROM jsonb_each_text(names) n WHERE lower(n.value) = @query::text) THEN 0
              WHEN EXISTS (SELECT 1 FROM jsonb_each_text(names) n WHERE lower(n.value) LIKE @prefix_pattern::text) THEN 1
              WHEN search_text LIKE @like_pattern::text THEN 2
              ELSE 3
          END,
          word_similarity(@query::text, fish_search_text(names, '{}')) DESC,
          word_similarity(@query::text, search_text) DESC,
          slug
 LIMIT @page_limit;

-- name: GetFish :one
SELECT * FROM fish WHERE id = @id;

-- name: CreateFish :one
INSERT INTO fish (slug, names, aliases, category, habitat)
VALUES (@slug, @names, @aliases, @category, @habitat)
RETURNING *;

-- name: UpdateFish :one
-- Changes only the fields that are given. The slug never changes: it is in
-- links and in search engine results.
UPDATE fish
   SET names     = coalesce(sqlc.narg('names'), names),
       aliases   = coalesce(sqlc.narg('aliases')::text[], aliases),
       category  = coalesce(sqlc.narg('category'), category),
       habitat   = coalesce(sqlc.narg('habitat'), habitat),
       is_active = coalesce(sqlc.narg('is_active'), is_active)
 WHERE id = @id
RETURNING *;
