-- +goose Up
-- +goose StatementBegin
-- Daftar resource yang disinkronkan dari Quran Foundation.
--
-- Sengaja migrasi terpisah dari DDL (0042) supaya menambah atau mematikan
-- resource tidak menuntut perubahan skema. Worker membangun filter kanonik dari
-- tabel ini; mengubah isinya mengubah filter_hash, dan hash yang berubah memicu
-- bootstrap ulang secara otomatis.
--
-- Semua ID di bawah sudah diverifikasi tersedia di production (rencana §3.6).
-- mushafs:2 adalah acuan pembagian halaman Qurafy (keputusan 3.2) — bukan
-- mushafs:4, meskipun keduanya sama-sama 604 halaman.

INSERT INTO qf_raw.sync_subscription (resource_group, resource_id, enabled, note) VALUES
    ('quran_core', '1', true, 'Sumber utama: chapter, verse, juz, hizb, page, sajda'),

    -- Acuan halaman. QCF V1 (Mushaf Madinah 1405 H): surah 96 utuh di satu
    -- halaman, cocok dengan mushaf fisik produk.
    ('mushafs', '2', true, 'Acuan page_number; QCF V1 = Mushaf Madinah 1405 H'),

    -- Terjemahan: Indonesia 33 = Kemenag, Inggris 20 = Saheeh International.
    -- Keduanya disimpan (D4). Pemetaan ini harus sama dengan
    -- build.translationResources dan definisi quran.v_verses.
    ('translations', '33', true, 'Terjemahan Indonesia (Kemenag) — untuk pool hikmah & fallback'),
    ('translations', '20', true, 'Terjemahan Inggris (Saheeh International)'),

    -- Audio per surah. Satu baris per qari; dipetakan lewat
    -- reciters.qf_chapter_recitation_id (3.7), bukan menebak ID sama.
    ('chapter_recitations', '2', true, 'AbdulBaset AbdulSamad — Murattal'),
    ('chapter_recitations', '3', true, 'Abdur-Rahman as-Sudais — Murattal'),
    ('chapter_recitations', '4', true, 'Abu Bakr al-Shatri — Murattal'),
    ('chapter_recitations', '6', true, 'Mahmoud Khalil Al-Husary — Murattal'),
    ('chapter_recitations', '7', true, 'Mishari Rashid al-Afasy — Murattal'),
    ('chapter_recitations', '9', true, 'Mohamed Siddiq al-Minshawi — Murattal'),
    ('chapter_recitations', '12', true, 'Mahmoud Khalil Al-Husary — Muallim'),

    -- Arti per kata: Inggris dan Indonesia, keduanya disimpan (D4).
    ('word_by_word_translations', '59', true, 'Arti per kata — Inggris'),
    ('word_by_word_translations', '100', true, 'Arti per kata — Indonesia'),

    -- Transliterasi latin per kata, dipakai apa adanya (D2).
    ('word_by_word_transliterations', '60', true, 'Transliterasi per kata')
ON CONFLICT (resource_group, resource_id) DO UPDATE
    SET enabled = EXCLUDED.enabled,
        note    = EXCLUDED.note;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Mengosongkan langganan, bukan menghapus tabel: tabelnya milik 0042.
-- Dibuat idempoten supaya down/up berulang tetap bersih.
DELETE FROM qf_raw.sync_subscription;
-- +goose StatementEnd
