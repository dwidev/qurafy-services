package build

import (
	"context"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5/pgxpool"
)

// JSONGetter adalah bagian client QF yang dibutuhkan untuk mengambil nama surah
// terjemahan. Dipersempit ke satu metode supaya pengujian tidak perlu server
// HTTP.
type JSONGetter interface {
	GetJSON(path string, target any) error
}

// ClientChapterNamer mengambil nama surah terjemahan dari API publik QF.
//
// Ini SATU-SATUNYA data Layer B yang tidak berasal dari Content Sync.
// Content Sync mengirim chapter tanpa nama terjemahan — record-nya hanya berisi
// name_arabic, name_simple, name_complex, revelation_place, revelation_order,
// bismillah_pre, verses_count. Padahal aplikasi memakai name_id untuk menampilkan
// nama surah (surah_model.dart: nameId ?? trId ?? nameEn).
//
// Penggantinya /chapters?language=xx, yang mengembalikan translated_name.
// Ukurannya 114 baris metadata katalog, bukan teks mushaf, dan nilainya sudah
// dicocokkan 114/114 identik dengan public.surahs sebelum dipakai.
type ClientChapterNamer struct {
	client JSONGetter
}

// NewClientChapterNamer membuat pengambil nama dari client QF.
func NewClientChapterNamer(client JSONGetter) *ClientChapterNamer {
	return &ClientChapterNamer{client: client}
}

// chaptersResponse adalah bentuk balasan /chapters yang kita butuhkan.
type chaptersResponse struct {
	Chapters []struct {
		ID             int `json:"id"`
		TranslatedName struct {
			LanguageName string `json:"language_name"`
			Name         string `json:"name"`
		} `json:"translated_name"`
	} `json:"chapters"`
}

// TranslatedNames mengembalikan peta id surah -> nama terjemahan.
//
// language memakai kode ISO dua huruf yang dikenal QF: "en", "id". Kode "id"
// sudah diverifikasi lewat /resources/languages (Indonesian, id 67).
func (n *ClientChapterNamer) TranslatedNames(ctx context.Context, language string) (map[int]string, error) {
	var resp chaptersResponse
	if err := n.client.GetJSON(fmt.Sprintf("/chapters?language=%s", language), &resp); err != nil {
		return nil, fmt.Errorf("ambil chapters language=%s: %w", language, err)
	}

	if len(resp.Chapters) != 114 {
		return nil, fmt.Errorf("chapters language=%s berisi %d, mau 114", language, len(resp.Chapters))
	}

	out := make(map[int]string, len(resp.Chapters))
	for _, c := range resp.Chapters {
		if c.TranslatedName.Name == "" {
			return nil, fmt.Errorf("surah %d tidak punya nama terjemahan untuk language=%s", c.ID, language)
		}
		out[c.ID] = c.TranslatedName.Name
	}

	return out, nil
}

// ReciterMapping adalah satu baris pemetaan qari internal ke resource QF.
type ReciterMapping struct {
	ReciterID    int
	RecitationID int
	ReciterName  string
}

// MappedReciters membaca pemetaan yang sudah tersimpan di public.reciters.
//
// Dipakai untuk memeriksa kelengkapan sebelum build audio: lebih baik tahu
// "3 qari belum dipetakan" di awal daripada menemukan audio timings kurang
// dari yang diharapkan tanpa penjelasan.
func MappedReciters(ctx context.Context, q *pgxpool.Pool) ([]ReciterMapping, error) {
	rows, err := q.Query(ctx, `
		SELECT id, qf_chapter_recitation_id, name
		FROM public.reciters
		WHERE qf_chapter_recitation_id IS NOT NULL
		ORDER BY id
	`)
	if err != nil {
		return nil, fmt.Errorf("baca pemetaan qari: %w", err)
	}
	defer rows.Close()

	var out []ReciterMapping
	for rows.Next() {
		var m ReciterMapping
		if err := rows.Scan(&m.ReciterID, &m.RecitationID, &m.ReciterName); err != nil {
			return nil, fmt.Errorf("pindai pemetaan qari: %w", err)
		}
		out = append(out, m)
	}

	return out, rows.Err()
}

// sortNames mengurutkan peta nama berdasarkan id. Dipakai saat menampilkan
// ringkasan supaya keluarannya deterministik.
func sortNames(m map[int]string) []int {
	ids := make([]int, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Ints(ids)

	return ids
}
