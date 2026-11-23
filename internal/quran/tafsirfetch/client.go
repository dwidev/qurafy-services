// Package tafsirfetch mengambil tafsir non-QF secara on-demand.
//
// Sumber non-QF hanya menyediakan satu file per surah, jadi satu request
// menghasilkan tafsir semua ayat dalam surah itu. Pemanggil (usecase) yang
// memutuskan ayat mana yang disimpan ke cache.
package tafsirfetch

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	equranBaseURL = "https://equran.id/api/v2/tafsir"
	// Tag rilis dipatok persis: alias @main/@v1 bisa menyajikan cache lama.
	spa5kBaseURL = "https://raw.githubusercontent.com/spa5k/tafsir_api/v1.2.2/tafsir"
)

// Client mengambil tafsir dari equran.id dan spa5k.
type Client struct {
	http       *http.Client
	equranBase string
	spa5kBase  string
}

// New membuat Client dengan timeout pendek: ini jalur request pengguna, bukan
// sinkronisasi, jadi menunggu lama lebih buruk daripada gagal cepat.
func New() *Client {
	return &Client{
		http:       &http.Client{Timeout: 10 * time.Second},
		equranBase: equranBaseURL,
		spa5kBase:  spa5kBaseURL,
	}
}

// FetchSurah mengembalikan teks tafsir per verse_key untuk satu surah.
// `kind` adalah "equran" atau "spa5k"; `slug` adalah path edisi spa5k.
func (c *Client) FetchSurah(ctx context.Context, kind, slug string, surah int) (map[string]string, error) {
	var url string
	if kind == "equran" {
		url = fmt.Sprintf("%s/%d", c.equranBase, surah)
	} else {
		url = fmt.Sprintf("%s/%s/%d.json", c.spa5kBase, slug, surah)
	}

	body, err := c.get(ctx, url)
	if err != nil {
		return nil, err
	}

	if kind == "equran" {
		return parseEquran(body, surah)
	}

	return parseSpa5k(body, surah)
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d dari %s", res.StatusCode, url)
	}

	return body, nil
}

// parseEquran membaca {data:{tafsir:[{ayat, teks}]}}.
func parseEquran(body []byte, surah int) (map[string]string, error) {
	var payload struct {
		Data struct {
			Tafsir []struct {
				Ayat int    `json:"ayat"`
				Teks string `json:"teks"`
			} `json:"tafsir"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("parse equran: %w", err)
	}

	out := make(map[string]string, len(payload.Data.Tafsir))
	for _, t := range payload.Data.Tafsir {
		out[fmt.Sprintf("%d:%d", surah, t.Ayat)] = t.Teks
	}

	return out, nil
}

// parseSpa5k membaca array [{surah, ayah, text}].
func parseSpa5k(body []byte, surah int) (map[string]string, error) {
	var records []struct {
		Surah int    `json:"surah"`
		Ayah  int    `json:"ayah"`
		Text  string `json:"text"`
	}
	if err := json.Unmarshal(body, &records); err != nil {
		return nil, fmt.Errorf("parse spa5k: %w", err)
	}

	out := make(map[string]string, len(records))
	for _, r := range records {
		out[fmt.Sprintf("%d:%d", surah, r.Ayah)] = r.Text
	}

	return out, nil
}
