// Command qf-poc adalah alat sekali pakai untuk memeriksa Content Sync QF.
//
// Buka pakai: hanya GET, tidak menulis ke database. Kredensial dibaca dari
// .env.production (atau environment). Token tidak pernah dicetak.
//
// Contoh:
//
//	go run ./cmd/qf-poc verify
//	go run ./cmd/qf-poc snapshot quran_core 1
//	go run ./cmd/qf-poc pages 2
//	go run ./cmd/qf-poc juz
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/joho/godotenv"

	"qurafy-services/internal/quran/foundation"
)

// kandidat resource yang diuji saat `verify`.
var kandidat = []struct {
	Group string
	IDs   []int
}{
	{"quran_core", []int{1}},
	{"mushafs", []int{1, 2, 4, 5, 11, 19}},
	{"translations", []int{33, 20}},
	{"chapter_recitations", []int{2, 3, 4, 6, 7, 9, 12}},
	{"word_by_word_translations", []int{59, 100}},
	{"word_by_word_transliterations", []int{60}},
}

func main() {
	_ = godotenv.Load(".env.production")

	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	client, err := newClient()
	if err != nil {
		fatal(err)
	}

	switch os.Args[1] {
	case "verify":
		err = runVerify(client)
	case "snapshot":
		err = runSnapshot(client, os.Args[2:])
	case "pages":
		err = runPages(client, os.Args[2:])
	case "juz":
		err = runJuz(client)
	case "mushaf-compare":
		err = runMushafCompare(client)
	case "parity":
		err = runParity(client)
	default:
		usage()
		os.Exit(1)
	}
	if err != nil {
		fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `qf-poc — alat sekali pakai untuk Content Sync QF

Perintah:
  verify                     cek resource mana yang tersedia
  snapshot <group> <id>      ringkas satu snapshot (mis. quran_core 1)
  pages <mushafID>           daftar halaman + ayat awal tiap halaman
  juz                        ringkas 30 juz dari quran_core:1
  mushaf-compare             bandingkan tata letak semua mushaf
  parity                     buktikan id ayat QF == verses.id lokal (Langkah 2)

Kredensial dibaca dari .env.production:
  QURAN_CLIENT_ID, QURAN_CLIENT_SECRET
  QURAN_API_AUTH_URL, QURAN_API_BASE_URL (opsional, default production)`)
}

func newClient() (*foundation.Client, error) {
	cfg := foundation.Config{
		ClientID:     os.Getenv("QURAN_CLIENT_ID"),
		ClientSecret: os.Getenv("QURAN_CLIENT_SECRET"),
		AuthURL:      os.Getenv("QURAN_API_AUTH_URL"),
		BaseURL:      os.Getenv("QURAN_API_BASE_URL"),
	}
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, fmt.Errorf("QURAN_CLIENT_ID / QURAN_CLIENT_SECRET kosong di .env.production")
	}
	c, err := foundation.New(cfg)
	if err != nil {
		return nil, err
	}
	fmt.Printf("Endpoint : %s\n", c.BaseURL())
	fmt.Printf("ClientID : %s...\n\n", firstN(cfg.ClientID, 8))
	return c, nil
}

func runVerify(c *foundation.Client) error {
	fmt.Printf("%-38s %-6s %-8s %s\n", "RESOURCE", "HTTP", "RECORDS", "KETERANGAN")
	fmt.Println(repeat("-", 92))

	ok, gagal := 0, 0
	for _, group := range kandidat {
		for _, id := range group.IDs {
			snap, err := c.FetchSnapshot(group.Group, id)
			label := fmt.Sprintf("%s:%d", group.Group, id)
			if err != nil {
				gagal++
				fmt.Printf("%-38s %-6s %-8s %v\n", label, "ERR", "-", firstN(err.Error(), 44))
				continue
			}
			ok++
			fmt.Printf("%-38s %-6s %-8d %s\n", label, "200", len(snap.Records), ringkasTipe(snap.CountByType()))
		}
	}
	fmt.Printf("\nBerhasil: %d, gagal: %d\n", ok, gagal)
	return nil
}

func runSnapshot(c *foundation.Client, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("pakai: snapshot <group> <id>")
	}
	id, err := strconv.Atoi(args[1])
	if err != nil {
		return fmt.Errorf("id harus angka: %w", err)
	}
	snap, err := c.FetchSnapshot(args[0], id)
	if err != nil {
		return err
	}

	fmt.Printf("Snapshot %s:%d\n", snap.ResourceGroup, snap.ResourceID)
	fmt.Printf("  schema_version=%d sync_sequence=%d\n", snap.SchemaVersion, snap.SyncSequence)
	fmt.Printf("  total record: %d\n\n", len(snap.Records))

	byType := snap.CountByType()
	tipe := make([]string, 0, len(byType))
	for t := range byType {
		tipe = append(tipe, t)
	}
	sort.Slice(tipe, func(i, j int) bool { return byType[tipe[i]] > byType[tipe[j]] })

	fmt.Printf("  %-24s %s\n", "RECORD_TYPE", "JUMLAH")
	for _, t := range tipe {
		fmt.Printf("  %-24s %d\n", t, byType[t])
	}
	return nil
}

func runPages(c *foundation.Client, args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("pakai: pages <mushafID>")
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return fmt.Errorf("mushafID harus angka: %w", err)
	}
	snap, err := c.FetchSnapshot("mushafs", id)
	if err != nil {
		return err
	}

	// Petakan verse_id -> verse_key lewat quran_core supaya terbaca.
	core, err := c.FetchSnapshot("quran_core", 1)
	if err != nil {
		return fmt.Errorf("ambil quran_core untuk verse_key: %w", err)
	}
	idToKey := make(map[int]string)
	for _, r := range core.Records {
		if r.RecordType() == "verse" {
			if vid, ok := r.Int("id"); ok {
				idToKey[vid] = r.String("verse_key")
			}
		}
	}

	pages := halamanDari(snap)
	fmt.Printf("mushafs:%d — %d halaman (acuan Qurafy)\n\n", id, len(pages))
	fmt.Printf("%-8s %-14s %-8s %s\n", "HALAMAN", "AYAT AWAL", "JUMLAH", "AYAT AKHIR")
	fmt.Println(repeat("-", 56))
	for _, p := range pages {
		first := idToKey[p.FirstID]
		last := idToKey[p.LastID]
		if first == "" {
			first = strconv.Itoa(p.FirstID)
		}
		if last == "" {
			last = strconv.Itoa(p.LastID)
		}
		fmt.Printf("%-8d %-14s %-8d %s\n", p.Number, first, p.Count, last)
	}
	return nil
}

func runJuz(c *foundation.Client) error {
	snap, err := c.FetchSnapshot("quran_core", 1)
	if err != nil {
		return err
	}

	idToKey := make(map[int]string)
	for _, r := range snap.Records {
		if r.RecordType() == "verse" {
			if id, ok := r.Int("id"); ok {
				idToKey[id] = r.String("verse_key")
			}
		}
	}

	type juz struct {
		Nomor int
		First string
		Last  string
	}
	var list []juz
	for _, r := range snap.Records {
		if r.RecordType() != "juz" {
			continue
		}
		n, _ := r.Int("juz_number")
		fid, _ := r.Int("first_verse_id")
		lid, _ := r.Int("last_verse_id")
		list = append(list, juz{Nomor: n, First: idToKey[fid], Last: idToKey[lid]})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Nomor < list[j].Nomor })

	fmt.Printf("%d juz dari quran_core:1\n\n", len(list))
	fmt.Printf("%-5s %-14s %s\n", "JUZ", "MULAI", "SAMPAI")
	fmt.Println(repeat("-", 34))
	for _, j := range list {
		fmt.Printf("%-5d %-14s %s\n", j.Nomor, j.First, j.Last)
	}
	return nil
}

func runMushafCompare(c *foundation.Client) error {
	uji := []string{"94:1", "96:1", "96:19", "2:255", "78:1", "18:1", "36:1"}

	core, err := c.FetchSnapshot("quran_core", 1)
	if err != nil {
		return err
	}
	keyToID := make(map[string]int)
	for _, r := range core.Records {
		if r.RecordType() == "verse" {
			if id, ok := r.Int("id"); ok {
				keyToID[r.String("verse_key")] = id
			}
		}
	}

	fmt.Printf("%-8s %-22s %-8s", "MUSHAF", "NAMA", "HALAMAN")
	for _, u := range uji {
		fmt.Printf(" %-10s", u)
	}
	fmt.Println()
	fmt.Println(repeat("-", 100))

	for _, id := range []int{1, 2, 4, 5, 11, 19} {
		snap, err := c.FetchSnapshot("mushafs", id)
		if err != nil {
			fmt.Printf("%-8d %-22s (gagal: %v)\n", id, "?", err)
			continue
		}
		nama := ""
		for _, r := range snap.Records {
			if r.RecordType() == "mushaf" {
				nama = r.String("name")
				break
			}
		}
		pages := halamanDari(snap)

		fmt.Printf("%-8d %-22s %-8d", id, firstN(nama, 22), len(pages))
		for _, u := range uji {
			vid, ok := keyToID[u]
			if !ok {
				fmt.Printf(" %-10s", "?")
				continue
			}
			fmt.Printf(" %-10s", halamanDariAyat(pages, vid))
		}
		fmt.Println()
	}
	return nil
}

// halamanInfo adalah satu baris mushaf_page yang sudah diresolusi.
type halamanInfo struct {
	Number  int
	FirstID int
	LastID  int
	Count   int
}

func halamanDari(snap *foundation.Snapshot) []halamanInfo {
	var out []halamanInfo
	for _, r := range snap.Records {
		if r.RecordType() != "mushaf_page" {
			continue
		}
		n, _ := r.Int("page_number")
		c, _ := r.Int("verses_count")
		fid, _ := r.Int("first_verse_id")
		lid, _ := r.Int("last_verse_id")
		out = append(out, halamanInfo{Number: n, FirstID: fid, LastID: lid, Count: c})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}

func halamanDariAyat(pages []halamanInfo, verseID int) string {
	for _, p := range pages {
		if verseID >= p.FirstID && verseID <= p.LastID {
			return strconv.Itoa(p.Number)
		}
	}
	return "?"
}

func ringkasTipe(m map[string]int) string {
	if len(m) == 0 {
		return ""
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
	b, _ := json.Marshal(m)
	_ = keys
	s := string(b)
	if len(s) > 44 {
		s = s[:44] + "..."
	}
	return s
}

func firstN(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func repeat(s string, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		out += s
	}
	return out
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "FATAL: %v\n", err)
	os.Exit(1)
}
