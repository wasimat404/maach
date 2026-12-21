-- +goose Up

-- Where a fish lives, which is how a Bengali market sorts its counter: pond
-- fish, river fish, fish from the estuaries and bheris, and sea fish. A fish's
-- category says what kind of thing it is (fish, prawn, crab, dried); its
-- habitat says what water it came from. The two are independent: a prawn can
-- be a pond prawn or an estuary prawn.
ALTER TABLE fish ADD COLUMN habitat text;

-- The seed, classified by where each is usually caught or farmed for the
-- Kolkata market. The catalogue's editors can change any of them.
UPDATE fish
   SET habitat = CASE
       WHEN slug IN ('rohu', 'katla', 'mrigal', 'charapona', 'bata', 'koi', 'magur', 'shingi', 'shol',
                     'tilapia', 'pangas', 'puti', 'mourala', 'golda-chingri', 'kucho-chingri', 'puti-shutki')
           THEN 'pond'
       WHEN slug IN ('ilish', 'aar', 'boal', 'chitol', 'folui', 'kajri', 'pabda', 'tangra', 'bele')
           THEN 'river'
       WHEN slug IN ('bhetki', 'parshe', 'topse', 'tiger-prawn', 'chapra-chingri', 'harina-chingri', 'crab')
           THEN 'estuary'
       WHEN slug IN ('pomfret', 'surmai', 'mackerel', 'sardine', 'tuna', 'bhola', 'gurjali', 'lote', 'amudi',
                     'shankar', 'sea-crab', 'lote-shutki', 'chingri-shutki')
           THEN 'sea'
   END;

-- Anything added since the seed takes the usual water for its category.
UPDATE fish
   SET habitat = CASE category
       WHEN 'freshwater' THEN 'pond'
       WHEN 'prawn' THEN 'estuary'
       WHEN 'crab' THEN 'estuary'
       ELSE 'sea'
   END
 WHERE habitat IS NULL;

ALTER TABLE fish
    ALTER COLUMN habitat SET NOT NULL,
    ADD CONSTRAINT fish_habitat_is_known CHECK (habitat IN ('pond', 'river', 'estuary', 'sea'));

-- +goose Down

ALTER TABLE fish DROP COLUMN habitat;
