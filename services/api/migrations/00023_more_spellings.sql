-- +goose Up

-- Spellings people type that the search did not find. Each was tried against
-- the catalogue and scored below the line at which a typed word counts as
-- close to a name (0.5, see catalog.minSimilarity): "pomplet" is 0.38 from
-- "pomfret", "toona" 0.22 from "tuna". Lowering the line for everyone would
-- let unrelated fish in; an alias says that this spelling means this fish.
--
-- Also here: Hindi spellings of names whose `hi` is a different word
-- ("इलिश" beside "हिल्सा"), and two descriptions people use as names.
-- An alias a fish already has is not added twice.
UPDATE fish f
   SET aliases = f.aliases || ARRAY(SELECT a FROM unnest(s.more) WITH ORDINALITY AS m(a, n)
                                     WHERE a <> ALL (f.aliases) ORDER BY n)
  FROM (VALUES ('ilish',         ARRAY['इलिश', 'इलीश']),
               ('rohu',          ARRAY['rahu']),
               ('pabda',         ARRAY['pafda', 'pabada']),
               ('pomfret',       ARRAY['pomplet', 'pamplet', 'pomphret', 'paplet', 'पापलेट']),
               ('tiger-prawn',   ARRAY['tiger shrimp']),
               ('magur',         ARRAY['magoor']),
               ('boal',          ARRAY['bowal']),
               ('aar',           ARRAY['arh']),
               ('chitol',        ARRAY['chetol']),
               ('parshe',        ARRAY['pashe']),
               ('crab',          ARRAY['kekda', 'kekra']),
               ('mackerel',      ARRAY['bangra', 'makrel']),
               ('tuna',          ARRAY['toona']),
               ('kucho-chingri', ARRAY['small prawn'])) AS s(slug, more)
 WHERE f.slug = s.slug;

-- +goose Down
UPDATE fish
   SET aliases = ARRAY(SELECT a FROM unnest(aliases) WITH ORDINALITY AS kept(a, n)
                        WHERE a <> ALL (ARRAY['इलिश', 'इलीश', 'rahu', 'pafda', 'pabada', 'pomplet', 'pamplet', 'pomphret', 'paplet',
                                              'पापलेट', 'tiger shrimp', 'magoor', 'bowal', 'arh', 'chetol', 'pashe',
                                              'kekda', 'kekra', 'bangra', 'makrel', 'toona', 'small prawn'])
                        ORDER BY n)
 WHERE slug IN ('ilish', 'rohu', 'pabda', 'pomfret', 'tiger-prawn', 'magur', 'boal', 'aar', 'chitol', 'parshe',
                'crab', 'mackerel', 'tuna', 'kucho-chingri');
