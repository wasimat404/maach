-- +goose Up

-- The launch catalogue: what a Kolkata fish market sells on an ordinary day.
-- English names are the ones used at the stall (Bengali names in Latin script),
-- with the textbook English name as an alias where one exists.
INSERT INTO fish (slug, names, aliases, category) VALUES
    ('rohu',            '{"en": "Rohu",            "bn": "রুই"}',            '{rui,ruhi,rohit}',                         'freshwater'),
    ('katla',           '{"en": "Katla",           "bn": "কাতলা"}',          '{catla,katol}',                            'freshwater'),
    ('mrigal',          '{"en": "Mrigal",          "bn": "মৃগেল"}',          '{mrigel,mirgel}',                          'freshwater'),
    ('charapona',       '{"en": "Charapona",       "bn": "চারাপোনা"}',       '{"chara pona","baby rohu"}',               'freshwater'),
    ('ilish',           '{"en": "Ilish",           "bn": "ইলিশ"}',           '{hilsa,elish,ilsa}',                       'freshwater'),
    ('pabda',           '{"en": "Pabda",           "bn": "পাবদা"}',          '{pabdah,"butter catfish"}',                'freshwater'),
    ('tangra',          '{"en": "Tangra",          "bn": "ট্যাংরা"}',         '{tengra,tengara}',                         'freshwater'),
    ('koi',             '{"en": "Koi",             "bn": "কই"}',             '{kawai,"climbing perch"}',                 'freshwater'),
    ('magur',           '{"en": "Magur",           "bn": "মাগুর"}',          '{mangur,"walking catfish"}',               'freshwater'),
    ('shingi',          '{"en": "Shingi",          "bn": "শিঙি"}',           '{singhi,singi,"stinging catfish"}',        'freshwater'),
    ('shol',            '{"en": "Shol",            "bn": "শোল"}',            '{sol,murrel,snakehead}',                   'freshwater'),
    ('boal',            '{"en": "Boal",            "bn": "বোয়াল"}',          '{boyal,wallago}',                          'freshwater'),
    ('aar',             '{"en": "Aar",             "bn": "আড়"}',             '{ayre,aor,"long whiskered catfish"}',      'freshwater'),
    ('chitol',          '{"en": "Chitol",          "bn": "চিতল"}',           '{chital,"clown knifefish"}',               'freshwater'),
    ('folui',           '{"en": "Folui",           "bn": "ফলুই"}',           '{foli,pholui,featherback}',                'freshwater'),
    ('bata',            '{"en": "Bata",            "bn": "বাটা"}',           '{}',                                       'freshwater'),
    ('parshe',          '{"en": "Parshe",          "bn": "পার্শে"}',          '{parse,parshey,mullet}',                   'freshwater'),
    ('mourala',         '{"en": "Mourala",         "bn": "মৌরলা"}',          '{morola,mola,"mola carplet"}',             'freshwater'),
    ('puti',            '{"en": "Puti",            "bn": "পুঁটি"}',           '{punti,puthi,barb}',                       'freshwater'),
    ('kajri',           '{"en": "Kajri",           "bn": "কাজরি"}',          '{kajuli,kajoli}',                          'freshwater'),
    ('bele',            '{"en": "Bele",            "bn": "বেলে"}',           '{bailla,goby}',                            'freshwater'),
    ('tilapia',         '{"en": "Tilapia",         "bn": "তেলাপিয়া"}',       '{telapia,tilapiya}',                       'freshwater'),
    ('pangas',          '{"en": "Pangas",          "bn": "পাঙাস"}',          '{pangash,pangasius,basa}',                 'freshwater'),
    ('bhetki',          '{"en": "Bhetki",          "bn": "ভেটকি"}',          '{bhekti,vetki,barramundi,koral,"sea bass"}', 'sea'),
    ('gurjali',         '{"en": "Gurjali",         "bn": "গুরজালি"}',        '{gurjaoli,rawas,"indian salmon"}',         'sea'),
    ('pomfret',         '{"en": "Pomfret",         "bn": "পমফ্রেট"}',         '{pamphlet,rupchanda,chanda,"silver pomfret"}', 'sea'),
    ('topse',           '{"en": "Topse",           "bn": "তোপসে"}',          '{topshe,tapsi,"mango fish"}',              'sea'),
    ('lote',            '{"en": "Lote",            "bn": "লটে"}',            '{lotte,loitta,"bombay duck",bombil}',      'sea'),
    ('bhola',           '{"en": "Bhola",           "bn": "ভোলা"}',           '{"bhola bhetki",croaker}',                 'sea'),
    ('surmai',          '{"en": "Surmai",          "bn": "সুরমাই"}',         '{"seer fish","king mackerel",vanjaram}',   'sea'),
    ('mackerel',        '{"en": "Mackerel",        "bn": "ম্যাকারেল"}',       '{bangda,"indian mackerel"}',               'sea'),
    ('sardine',         '{"en": "Sardine",         "bn": "সার্ডিন"}',         '{khoira,mathi}',                           'sea'),
    ('tuna',            '{"en": "Tuna",            "bn": "টুনা"}',           '{}',                                       'sea'),
    ('shankar',         '{"en": "Shankar",         "bn": "শংকর"}',           '{sankar,shankor,stingray}',                'sea'),
    ('amudi',           '{"en": "Amudi",           "bn": "আমুদি"}',          '{amodi,anchovy}',                          'sea'),
    ('golda-chingri',   '{"en": "Golda Chingri",   "bn": "গলদা চিংড়ি"}',    '{galda,scampi,"giant river prawn","golda prawn"}', 'prawn'),
    ('tiger-prawn',     '{"en": "Tiger Prawn",     "bn": "বাগদা চিংড়ি"}',   '{bagda,"bagda chingri"}',                  'prawn'),
    ('chapra-chingri',  '{"en": "Chapra Chingri",  "bn": "চাপড়া চিংড়ি"}',  '{chapda,"white prawn"}',                   'prawn'),
    ('harina-chingri',  '{"en": "Harina Chingri",  "bn": "হরিণা চিংড়ি"}',   '{horina,"brown shrimp"}',                  'prawn'),
    ('kucho-chingri',   '{"en": "Kucho Chingri",   "bn": "কুচো চিংড়ি"}',    '{kuncho,"small shrimp"}',                  'prawn'),
    ('crab',            '{"en": "Crab",            "bn": "কাঁকড়া"}',        '{kankra,kakra,"mud crab"}',                'crab'),
    ('sea-crab',        '{"en": "Sea Crab",        "bn": "সামুদ্রিক কাঁকড়া"}', '{"blue crab","blue swimmer crab"}',     'crab'),
    ('lote-shutki',     '{"en": "Lote Shutki",     "bn": "লটে শুঁটকি"}',     '{"loitta shutki","dried bombay duck"}',    'dried'),
    ('chingri-shutki',  '{"en": "Chingri Shutki",  "bn": "চিংড়ি শুঁটকি"}',  '{"dried shrimp","dried prawn"}',           'dried'),
    ('puti-shutki',     '{"en": "Puti Shutki",     "bn": "পুঁটি শুঁটকি"}',    '{"dried puti","punti shutki"}',            'dried');

-- +goose Down

-- Only the rows this migration added. vendor_items, the one table that refers
-- to fish, is created by a later migration and so is already gone by now.
DELETE FROM fish
 WHERE slug IN ('rohu', 'katla', 'mrigal', 'charapona', 'ilish', 'pabda', 'tangra', 'koi', 'magur', 'shingi',
                'shol', 'boal', 'aar', 'chitol', 'folui', 'bata', 'parshe', 'mourala', 'puti', 'kajri', 'bele',
                'tilapia', 'pangas', 'bhetki', 'gurjali', 'pomfret', 'topse', 'lote', 'bhola', 'surmai',
                'mackerel', 'sardine', 'tuna', 'shankar', 'amudi', 'golda-chingri', 'tiger-prawn',
                'chapra-chingri', 'harina-chingri', 'kucho-chingri', 'crab', 'sea-crab', 'lote-shutki',
                'chingri-shutki', 'puti-shutki');
