package tafsirfetch

import "testing"

func TestParseEquran(t *testing.T) {
	body := []byte(`{"code":200,"data":{"tafsir":[{"ayat":1,"teks":"satu"},{"ayat":2,"teks":""}]}}`)

	got, err := parseEquran(body, 2)
	if err != nil {
		t.Fatalf("parseEquran: %v", err)
	}

	if len(got) != 2 || got["2:1"] != "satu" {
		t.Fatalf("hasil tidak sesuai: %#v", got)
	}
	if _, ok := got["2:2"]; !ok {
		t.Fatalf("ayat tanpa teks harus tetap ada: %#v", got)
	}
}

func TestParseSpa5k(t *testing.T) {
	body := []byte(`[{"surah":114,"ayah":1,"text":"satu"},{"surah":114,"ayah":2,"text":"dua"}]`)

	got, err := parseSpa5k(body, 114)
	if err != nil {
		t.Fatalf("parseSpa5k: %v", err)
	}

	if got["114:1"] != "satu" || got["114:2"] != "dua" {
		t.Fatalf("hasil tidak sesuai: %#v", got)
	}
}
