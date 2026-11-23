-- +goose Up
-- +goose StatementBegin
-- Menambah qari khusus audio full-surah (media player). Qari ini TIDAK punya
-- audio per ayat, jadi has_ayah_audio = false dan reader tidak boleh memakainya.
--
-- Default kolom sengaja false: qari baru wajib dinyatakan eksplisit. Kalau
-- default true, setiap qari full-surah akan ikut dianggap punya audio per ayat
-- dan reader memutar suara qari lain (fallback Alafasy) tanpa error.
ALTER TABLE public.reciters
    ADD COLUMN IF NOT EXISTS has_ayah_audio boolean NOT NULL DEFAULT false;

-- Tujuh qari lama memang punya audio per ayat.
UPDATE public.reciters
   SET has_ayah_audio = true
 WHERE id IN (2, 3, 4, 6, 7, 9, 12);

-- sample_audio_url = berkas full-surah Al-Fatihah (chapter 1) dari CDN.
INSERT INTO public.reciters
    (id, name, style, sample_audio_url, is_active, has_ayah_audio, qf_chapter_recitation_id)
VALUES
    (5,   'Hani ar-Rifai',        'Murattal', 'https://download.quranicaudio.com/qdc/hani_ar_rifai/murattal/1.mp3',      true, false, 5),
    (10,  'Sa`ud ash-Shuraym',    'Murattal', 'https://download.quranicaudio.com/qdc/saud_ash-shuraym/murattal/001.mp3',  true, false, 10),
    (11,  'AbdulMuhsin al-Qasim', 'Murattal', 'https://download.quranicaudio.com/quran/abdul_muhsin_alqasim/001.mp3',    true, false, 11),
    (13,  'Sa`d al-Ghamidi',      'Murattal', 'https://download.quranicaudio.com/quran/sa3d_al-ghaamidi/complete//001.mp3', true, false, 13),
    (15,  'AbdulBari ath-Thubaity','Murattal','https://download.quranicaudio.com/quran/thubaity//001.mp3',               true, false, 15),
    (17,  'Sahl Yasin',           'Murattal', 'https://download.quranicaudio.com/quran/sahl_yaaseen/001.mp3',            true, false, 17),
    (18,  'Salah Bukhatir',       'Murattal', 'https://download.quranicaudio.com/quran/salaah_bukhaatir//001.mp3',       true, false, 18),
    (22,  'Muhammad Ayyoob',      'Murattal', 'https://download.quranicaudio.com/quran/muhammad_ayyoob//001.mp3',        true, false, 22),
    (97,  'Yasser ad-Dussary',    'Murattal', 'https://download.quranicaudio.com/quran/yasser_ad-dussary//001.mp3',      true, false, 97),
    (104, 'Nasser Al Qatami',     'Murattal', 'https://download.quranicaudio.com/quran/nasser_bin_ali_alqatami//001.mp3', true, false, 104),
    (159, 'Maher al-Muaiqly',     'Murattal', 'https://download.quranicaudio.com/quran/maher_almu3aiqly/year1440//001.mp3', true, false, 159),
    (161, 'Khalifah Al Tunaiji',  'Murattal', 'https://download.quranicaudio.com/qdc/khalifah_taniji/murattal/1.mp3',    true, false, 161)
ON CONFLICT (id) DO UPDATE SET
    name                    = EXCLUDED.name,
    style                   = EXCLUDED.style,
    sample_audio_url        = EXCLUDED.sample_audio_url,
    is_active               = EXCLUDED.is_active,
    has_ayah_audio          = EXCLUDED.has_ayah_audio,
    qf_chapter_recitation_id = EXCLUDED.qf_chapter_recitation_id;

-- Tanpa langganan ini, snapshot qari baru tidak pernah ditarik dan
-- surah_audio_timings-nya kosong tanpa error. Menambah baris di sini juga
-- mengubah filter_hash sehingga siklus sync berikutnya bootstrap ulang.
INSERT INTO qf_raw.sync_subscription (resource_group, resource_id, enabled, note) VALUES
    ('chapter_recitations', '5',   true, 'Hani ar-Rifai — Murattal'),
    ('chapter_recitations', '10',  true, 'Sa`ud ash-Shuraym — Murattal'),
    ('chapter_recitations', '11',  true, 'AbdulMuhsin al-Qasim — Murattal'),
    ('chapter_recitations', '13',  true, 'Sa`d al-Ghamidi — Murattal'),
    ('chapter_recitations', '15',  true, 'AbdulBari ath-Thubaity — Murattal'),
    ('chapter_recitations', '17',  true, 'Sahl Yasin — Murattal'),
    ('chapter_recitations', '18',  true, 'Salah Bukhatir — Murattal'),
    ('chapter_recitations', '22',  true, 'Muhammad Ayyoob — Murattal'),
    ('chapter_recitations', '97',  true, 'Yasser ad-Dussary — Murattal'),
    ('chapter_recitations', '104', true, 'Nasser Al Qatami — Murattal'),
    ('chapter_recitations', '159', true, 'Maher al-Muaiqly — Murattal'),
    ('chapter_recitations', '161', true, 'Khalifah Al Tunaiji — Murattal')
ON CONFLICT (resource_group, resource_id) DO UPDATE
    SET enabled = EXCLUDED.enabled,
        note    = EXCLUDED.note;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM qf_raw.sync_subscription
 WHERE resource_group = 'chapter_recitations'
   AND resource_id IN ('5','10','11','13','15','17','18','22','97','104','159','161');

-- surah_audio_timings ikut terhapus lewat ON DELETE CASCADE.
DELETE FROM public.reciters
 WHERE id IN (5, 10, 11, 13, 15, 17, 18, 22, 97, 104, 159, 161);

ALTER TABLE public.reciters DROP COLUMN IF EXISTS has_ayah_audio;
-- +goose StatementEnd
