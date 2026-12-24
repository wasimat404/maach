-- +goose Up

-- Hindi names for the catalogue and the cuts, for customers who use the app
-- in Hindi. Most of these fish have no Hindi name of their own: a Hindi
-- speaker at a Kolkata stall asks for them by the Bengali name, so that is
-- what is written here, in Devanagari. Where Hindi has its own word in common
-- use (hilsa, bangda, kekda, jhinga) it is used.
--
-- names feeds fish.search_text, so a search typed or spoken in Hindi finds
-- the fish from here on.
UPDATE fish
   SET names = names || jsonb_build_object('hi', v.hi)
  FROM (VALUES
        ('rohu', 'रोहू'), ('katla', 'कतला'), ('mrigal', 'मृगल'), ('charapona', 'चारापोना'),
        ('ilish', 'हिल्सा'), ('pabda', 'पाबदा'), ('tangra', 'टेंगरा'), ('koi', 'कोई'),
        ('magur', 'मांगुर'), ('shingi', 'सिंघी'), ('shol', 'शोल'), ('boal', 'बोआल'),
        ('aar', 'आड़'), ('chitol', 'चीतल'), ('folui', 'फोलुई'), ('bata', 'बाटा'),
        ('parshe', 'पारशे'), ('mourala', 'मौरला'), ('puti', 'पुंटी'), ('kajri', 'काजरी'),
        ('bele', 'बेले'), ('tilapia', 'तिलापिया'), ('pangas', 'पंगास'),
        ('bhetki', 'भेटकी'), ('bhola', 'भोला'), ('gurjali', 'गुरजाली'), ('lote', 'लोटे'),
        ('mackerel', 'बांगड़ा'), ('pomfret', 'पॉम्फ्रेट'), ('sardine', 'सार्डिन'), ('shankar', 'शंकर'),
        ('surmai', 'सुरमई'), ('topse', 'तोपसे'), ('tuna', 'टूना'), ('amudi', 'आमुदी'),
        ('tiger-prawn', 'टाइगर झींगा'), ('golda-chingri', 'गोल्डा झींगा'), ('chapra-chingri', 'चापड़ा झींगा'),
        ('harina-chingri', 'हरिना झींगा'), ('kucho-chingri', 'कुचो झींगा'),
        ('crab', 'केकड़ा'), ('sea-crab', 'समुद्री केकड़ा'),
        ('chingri-shutki', 'सूखा झींगा'), ('lote-shutki', 'सूखी लोटे'), ('puti-shutki', 'सूखी पुंटी')
       ) AS v(slug, hi)
 WHERE fish.slug = v.slug
   AND NOT fish.names ? 'hi';

UPDATE cut_types
   SET names = names || jsonb_build_object('hi', v.hi)
  FROM (VALUES
        ('whole', 'साबुत'), ('cleaned', 'साफ़ किया हुआ'), ('bengali_cut', 'बंगाली कट'),
        ('curry_cut', 'करी कट'), ('steaks', 'स्टेक'), ('fillet', 'फ़िले')
       ) AS v(code, hi)
 WHERE cut_types.code = v.code;

-- +goose Down
-- Back to a catalogue that knows two languages: every Hindi name goes,
-- including any an admin or a store has added since.
UPDATE vendor_items SET names_override = names_override - 'hi' WHERE names_override ? 'hi';
UPDATE cut_types SET names = names - 'hi';
UPDATE fish SET names = names - 'hi';
