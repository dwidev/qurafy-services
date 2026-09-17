package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

var footnoteRegex = regexp.MustCompile(`<sup[^>]*>.*?</sup>`)

var verifiedReciters = []Reciter{
	{ID: 7, Name: "Mishari Rashid al-`Afasy", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Alafasy/mp3/001001.mp3"},
	{ID: 6, Name: "Mahmoud Khalil Al-Husary", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Husary/mp3/001001.mp3"},
	{ID: 12, Name: "Mahmoud Khalil Al-Husary", Style: "Muallim", SampleAudioURL: "https://verses.quran.com/Husary/Muallim/mp3/001001.mp3"},
	{ID: 2, Name: "AbdulBaset AbdulSamad", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/AbdulBaset/Murattal/mp3/001001.mp3"},
	{ID: 9, Name: "Mohamed Siddiq al-Minshawi", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Minshawy/Murattal/mp3/001001.mp3"},
	{ID: 4, Name: "Abu Bakr al-Shatri", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Shatri/mp3/001001.mp3"},
	{ID: 3, Name: "Abdur-Rahman as-Sudais", Style: "Murattal", SampleAudioURL: "https://verses.quran.com/Sudais/mp3/001001.mp3"},
}

func main() {
	startTime := time.Now()
	_ = godotenv.Load(".env.local", ".env.uat", ".env")

	concurrency := flag.Int("concurrency", 16, "Number of concurrent workers for API fetch")
	flag.Parse()

	databaseURL := os.Getenv("DATABASE_URL_MIGRATOR")
	if databaseURL == "" {
		databaseURL = os.Getenv("DATABASE_URL")
	}
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "❌ Error: DATABASE_URL_MIGRATOR or DATABASE_URL is required")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Error parsing db config: %v\n", err)
		os.Exit(1)
	}
	poolConfig.MaxConns = int32(*concurrency + 4)

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Error creating db pool: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "❌ Error pinging db: %v\n", err)
		os.Exit(1)
	}

	httpClient := &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        *concurrency * 2,
			MaxIdleConnsPerHost: *concurrency * 2,
			IdleConnTimeout:     30 * time.Second,
		},
		Timeout: 25 * time.Second,
	}

	fmt.Println("🚀 === Starting Quran Master Data Seeder ===")

	// 1. Fetch & Seed Chapters (Surahs)
	barChapters := NewProgressBar("⏳ [Phase 1/4] Surahs Metadata Fetching", 2)
	barChapters.Update("Fetching EN and ID surah names...")
	chapters, err := fetchAndSeedSurahs(ctx, httpClient, pool, barChapters)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n❌ SQL/Network Error in Phase 1 (Surahs): %v\n", err)
		os.Exit(1)
	}
	barChapters.Finish(fmt.Sprintf("%d Surahs saved to PostgreSQL", len(chapters)))

	// 2. Fetch & Seed Verses + Words in Parallel (Local cache with online fallback)
	barVerses := NewProgressBar("⏳ [Phase 2/4] Verses, Words & Translations", len(chapters))
	totalVerses, err := seedVersesSmart(ctx, httpClient, pool, chapters, *concurrency, barVerses)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n❌ SQL/Network Error in Phase 2 (Verses): %v\n", err)
		os.Exit(1)
	}
	barVerses.Finish(fmt.Sprintf("%d Verses + Words saved to PostgreSQL", totalVerses))

	// 3. Seed Reciters
	barReciters := NewProgressBar("⏳ [Phase 3/4] Master Reciters", len(verifiedReciters))
	if err := seedReciters(ctx, pool, verifiedReciters, barReciters); err != nil {
		fmt.Fprintf(os.Stderr, "\n❌ SQL Error in Phase 3 (Reciters): %v\n", err)
		os.Exit(1)
	}
	barReciters.Finish(fmt.Sprintf("%d Verified Reciters saved to PostgreSQL", len(verifiedReciters)))

	// 4. Fetch & Seed Audio Timings in Parallel
	totalAudioJobs := len(verifiedReciters) * len(chapters)
	barAudio := NewProgressBar("⏳ [Phase 4/4] Audio Timings & Karaoke Segments", totalAudioJobs)
	audioCount, err := fetchAndSeedAudioParallel(ctx, httpClient, pool, verifiedReciters, chapters, *concurrency, barAudio)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n❌ SQL/Network Error in Phase 4 (Audio Timings): %v\n", err)
		os.Exit(1)
	}
	barAudio.Finish(fmt.Sprintf("%d Audio Timing Records saved to PostgreSQL", audioCount))

	// Direct Verification Count Query
	var dbSurahs, dbVerses, dbReciters, dbTimings int64
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM surahs").Scan(&dbSurahs)
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM verses").Scan(&dbVerses)
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM reciters").Scan(&dbReciters)
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM surah_audio_timings").Scan(&dbTimings)

	elapsed := time.Since(startTime)
	fmt.Printf("\n📊 === PostgreSQL Data Verification Summary ===\n")
	fmt.Printf("   ├─ surahs:              %d rows\n", dbSurahs)
	fmt.Printf("   ├─ verses:              %d rows\n", dbVerses)
	fmt.Printf("   ├─ reciters:            %d rows\n", dbReciters)
	fmt.Printf("   └─ surah_audio_timings: %d rows\n", dbTimings)
	fmt.Printf("🏁 === All Quran Data Seeded Successfully in %.2f seconds! ===\n", elapsed.Seconds())
}

func fetchJSON(ctx context.Context, client *http.Client, url string, target interface{}) error {
	var resp *http.Response
	var err error
	for attempt := 1; attempt <= 4; attempt++ {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err = client.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			break
		}
		if resp != nil {
			resp.Body.Close()
		}
		time.Sleep(time.Duration(attempt*400) * time.Millisecond)
	}
	if err != nil {
		return fmt.Errorf("fetch %s: %w", url, err)
	}
	if resp == nil || resp.StatusCode != http.StatusOK {
		status := "unknown"
		if resp != nil {
			status = resp.Status
		}
		return fmt.Errorf("fetch %s failed with status: %s", url, status)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read body %s: %w", url, err)
	}
	return json.Unmarshal(body, target)
}

func fetchAndSeedSurahs(ctx context.Context, client *http.Client, pool *pgxpool.Pool, bar *ProgressBar) ([]SurahRecord, error) {
	var enResp, idResp ChaptersResponse
	var wg sync.WaitGroup
	var enErr, idErr error

	wg.Add(2)
	go func() {
		defer wg.Done()
		enErr = fetchJSON(ctx, client, "https://api.quran.com/api/v4/chapters?language=en", &enResp)
		bar.Update("Downloaded EN chapters metadata")
	}()
	go func() {
		defer wg.Done()
		idErr = fetchJSON(ctx, client, "https://api.quran.com/api/v4/chapters?language=id", &idResp)
		bar.Update("Downloaded ID chapters metadata")
	}()
	wg.Wait()

	if enErr != nil {
		return nil, fmt.Errorf("fetch chapters EN: %w", enErr)
	}
	if idErr != nil {
		return nil, fmt.Errorf("fetch chapters ID: %w", idErr)
	}

	idMap := make(map[int16]string, len(idResp.Chapters))
	for _, c := range idResp.Chapters {
		idMap[c.ID] = c.TranslatedName.Name
	}

	records := make([]SurahRecord, 0, len(enResp.Chapters))
	for _, c := range enResp.Chapters {
		records = append(records, SurahRecord{
			ID:              c.ID,
			NameArabic:      c.NameArabic,
			NameSimple:      c.NameSimple,
			NameEn:          c.TranslatedName.Name,
			NameId:          idMap[c.ID],
			RevelationPlace: c.RevelationPlace,
			RevelationOrder: c.RevelationOrder,
			BismillahPre:    c.BismillahPre,
			VersesCount:     c.VersesCount,
			StartPage:       c.Pages[0],
			EndPage:         c.Pages[1],
		})
	}

	query := `
		INSERT INTO surahs (
			id, name_arabic, name_simple, name_en, name_id,
			revelation_place, revelation_order, bismillah_pre,
			verses_count, start_page, end_page
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (id) DO UPDATE SET
			name_arabic = EXCLUDED.name_arabic,
			name_simple = EXCLUDED.name_simple,
			name_en = EXCLUDED.name_en,
			name_id = EXCLUDED.name_id,
			revelation_place = EXCLUDED.revelation_place,
			revelation_order = EXCLUDED.revelation_order,
			bismillah_pre = EXCLUDED.bismillah_pre,
			verses_count = EXCLUDED.verses_count,
			start_page = EXCLUDED.start_page,
			end_page = EXCLUDED.end_page
	`

	for _, s := range records {
		_, err := pool.Exec(ctx, query,
			s.ID, s.NameArabic, s.NameSimple, s.NameEn, s.NameId,
			s.RevelationPlace, s.RevelationOrder, s.BismillahPre,
			s.VersesCount, s.StartPage, s.EndPage,
		)
		if err != nil {
			return nil, fmt.Errorf("insert surah %d: %w", s.ID, err)
		}
	}

	return records, nil
}

func cleanTranslation(text string) string {
	return strings.TrimSpace(footnoteRegex.ReplaceAllString(text, ""))
}

type LocalSurahFile struct {
	Surah  int16 `json:"surah"`
	Verses []struct {
		N      int16  `json:"n"`
		Key    string `json:"key"`
		Arabic string `json:"arabic"`
		Page   int16  `json:"page"`
		Juz    int16  `json:"juz"`
		En     string `json:"en"`
		Id     string `json:"id"`
		Words  []struct {
			A  string `json:"a"`
			En string `json:"en"`
			Id string `json:"id"`
		} `json:"words"`
	} `json:"verses"`
}

func seedVersesSmart(ctx context.Context, client *http.Client, pool *pgxpool.Pool, chapters []SurahRecord, concurrency int, bar *ProgressBar) (int64, error) {
	// Try local pre-downloaded static JSON first
	localDir := "tadabbur/static/quran"
	if _, err := os.Stat(filepath.Join(localDir, "1.json")); err == nil {
		return seedVersesFromLocal(ctx, pool, chapters, localDir, bar)
	}

	// Fallback to online fetch
	return fetchAndSeedVersesOnline(ctx, client, pool, chapters, concurrency, bar)
}

func seedVersesFromLocal(ctx context.Context, pool *pgxpool.Pool, chapters []SurahRecord, dir string, bar *ProgressBar) (int64, error) {
	query := `
		INSERT INTO verses (
			id, surah_id, verse_number, verse_key,
			juz_number, page_number, text_uthmani,
			translation_id, translation_en, words
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			surah_id = EXCLUDED.surah_id,
			verse_number = EXCLUDED.verse_number,
			verse_key = EXCLUDED.verse_key,
			juz_number = EXCLUDED.juz_number,
			page_number = EXCLUDED.page_number,
			text_uthmani = EXCLUDED.text_uthmani,
			translation_id = EXCLUDED.translation_id,
			translation_en = EXCLUDED.translation_en,
			words = EXCLUDED.words
	`

	var globalIndex int16 = 1
	for _, c := range chapters {
		path := filepath.Join(dir, fmt.Sprintf("%d.json", c.ID))
		data, err := os.ReadFile(path)
		if err != nil {
			return 0, fmt.Errorf("read local json %s: %w", path, err)
		}

		var sf LocalSurahFile
		if err := json.Unmarshal(data, &sf); err != nil {
			return 0, fmt.Errorf("unmarshal local json %s: %w", path, err)
		}

		for _, v := range sf.Verses {
			wordsJSON, _ := json.Marshal(v.Words)
			_, err = pool.Exec(ctx, query,
				globalIndex, c.ID, v.N, v.Key,
				v.Juz, v.Page, v.Arabic,
				v.Id, v.En, wordsJSON,
			)
			if err != nil {
				return 0, fmt.Errorf("insert verse %s (global %d): %w", v.Key, globalIndex, err)
			}
			globalIndex++
		}
		bar.Update(fmt.Sprintf("✓ Surah %03d (%s) loaded", c.ID, c.NameSimple))
	}

	return int64(globalIndex - 1), nil
}

type SurahVersesResult struct {
	SurahID int16
	Verses  []VerseRecord
	Err     error
}

func fetchAndSeedVersesOnline(ctx context.Context, client *http.Client, pool *pgxpool.Pool, chapters []SurahRecord, concurrency int, bar *ProgressBar) (int64, error) {
	chJobs := make(chan SurahRecord, len(chapters))
	chResults := make(chan SurahVersesResult, len(chapters))

	for _, c := range chapters {
		chJobs <- c
	}
	close(chJobs)

	var wg sync.WaitGroup
	for workerID := 1; workerID <= concurrency; workerID++ {
		wg.Add(1)
		go func(wID int) {
			defer wg.Done()
			for surah := range chJobs {
				select {
				case <-ctx.Done():
					return
				default:
				}

				bar.SetStatus(fmt.Sprintf("[Worker #%02d] Fetching Surah %03d (%s)...", wID, surah.ID, surah.NameSimple))

				versesURL := fmt.Sprintf("https://api.qurancdn.com/api/qdc/verses/by_chapter/%d?words=true&word_fields=text_qpc_hafs,location,verse_key&per_page=300", surah.ID)
				transURL := fmt.Sprintf("https://api.quran.com/api/v4/verses/by_chapter/%d?translations=33,20&per_page=300", surah.ID)

				var vResp VersesResponse
				var tResp VersesResponse

				var fetchWg sync.WaitGroup
				var vErr, tErr error
				fetchWg.Add(2)
				go func() {
					defer fetchWg.Done()
					vErr = fetchJSON(ctx, client, versesURL, &vResp)
				}()
				go func() {
					defer fetchWg.Done()
					tErr = fetchJSON(ctx, client, transURL, &tResp)
				}()
				fetchWg.Wait()

				if vErr != nil || tErr != nil {
					chResults <- SurahVersesResult{SurahID: surah.ID, Err: fmt.Errorf("vErr: %v, tErr: %v", vErr, tErr)}
					continue
				}

				transMapID := make(map[string]string, len(tResp.Verses))
				transMapEN := make(map[string]string, len(tResp.Verses))
				for _, tv := range tResp.Verses {
					for _, tr := range tv.Translations {
						if tr.ResourceID == 33 {
							transMapID[tv.VerseKey] = cleanTranslation(tr.Text)
						} else if tr.ResourceID == 20 {
							transMapEN[tv.VerseKey] = cleanTranslation(tr.Text)
						}
					}
				}

				verseRecords := make([]VerseRecord, 0, len(vResp.Verses))
				for _, v := range vResp.Verses {
					type WordItem struct {
						A  string `json:"a"`
						En string `json:"en"`
						Id string `json:"id"`
					}
					wordsList := make([]WordItem, 0, len(v.Words))
					for _, w := range v.Words {
						wordsList = append(wordsList, WordItem{
							A:  w.QpcUthmaniHafs,
							En: w.Translation.Text,
							Id: w.Translation.Text,
						})
					}
					wordsJSON, _ := json.Marshal(wordsList)

					verseRecords = append(verseRecords, VerseRecord{
						SurahID:       surah.ID,
						VerseNumber:   v.VerseNumber,
						VerseKey:      v.VerseKey,
						JuzNumber:     v.JuzNumber,
						PageNumber:    v.PageNumber,
						TextUthmani:   v.QpcUthmaniHafs,
						TranslationId: transMapID[v.VerseKey],
						TranslationEn: transMapEN[v.VerseKey],
						WordsJSON:     wordsJSON,
					})
				}

				bar.Update(fmt.Sprintf("[Worker #%02d] ✓ Surah %03d (%s) ready", wID, surah.ID, surah.NameSimple))
				chResults <- SurahVersesResult{SurahID: surah.ID, Verses: verseRecords}
			}
		}(workerID)
	}

	go func() {
		wg.Wait()
		close(chResults)
	}()

	resultsBySurah := make(map[int16][]VerseRecord, len(chapters))
	for res := range chResults {
		if res.Err != nil {
			return 0, fmt.Errorf("surah %d fetch error: %w", res.SurahID, res.Err)
		}
		resultsBySurah[res.SurahID] = res.Verses
	}

	query := `
		INSERT INTO verses (
			id, surah_id, verse_number, verse_key,
			juz_number, page_number, text_uthmani,
			translation_id, translation_en, words
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			surah_id = EXCLUDED.surah_id,
			verse_number = EXCLUDED.verse_number,
			verse_key = EXCLUDED.verse_key,
			juz_number = EXCLUDED.juz_number,
			page_number = EXCLUDED.page_number,
			text_uthmani = EXCLUDED.text_uthmani,
			translation_id = EXCLUDED.translation_id,
			translation_en = EXCLUDED.translation_en,
			words = EXCLUDED.words
	`

	var globalIndex int16 = 1
	for _, c := range chapters {
		verses := resultsBySurah[c.ID]
		for _, v := range verses {
			_, err := pool.Exec(ctx, query,
				globalIndex, v.SurahID, v.VerseNumber, v.VerseKey,
				v.JuzNumber, v.PageNumber, v.TextUthmani,
				v.TranslationId, v.TranslationEn, v.WordsJSON,
			)
			if err != nil {
				return 0, fmt.Errorf("insert verse %s (global %d): %w", v.VerseKey, globalIndex, err)
			}
			globalIndex++
		}
	}

	return int64(globalIndex - 1), nil
}

func seedReciters(ctx context.Context, pool *pgxpool.Pool, reciters []Reciter, bar *ProgressBar) error {
	query := `
		INSERT INTO reciters (id, name, style, sample_audio_url, is_active)
		VALUES ($1, $2, $3, $4, true)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			style = EXCLUDED.style,
			sample_audio_url = EXCLUDED.sample_audio_url,
			is_active = EXCLUDED.is_active
	`

	for _, r := range reciters {
		_, err := pool.Exec(ctx, query, r.ID, r.Name, r.Style, r.SampleAudioURL)
		if err != nil {
			return fmt.Errorf("insert reciter %d (%s): %w", r.ID, r.Name, err)
		}
		bar.Update(fmt.Sprintf("Reciter %d: %s (%s)", r.ID, r.Name, r.Style))
	}

	return nil
}

type AudioJob struct {
	ReciterID   int16
	ReciterName string
	SurahID     int16
	SurahName   string
}

func fetchAndSeedAudioParallel(ctx context.Context, client *http.Client, pool *pgxpool.Pool, reciters []Reciter, chapters []SurahRecord, concurrency int, bar *ProgressBar) (int64, error) {
	query := `
		INSERT INTO surah_audio_timings (
			reciter_id, surah_id, audio_url, duration_ms, verse_timings
		) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (reciter_id, surah_id) DO UPDATE SET
			audio_url = EXCLUDED.audio_url,
			duration_ms = EXCLUDED.duration_ms,
			verse_timings = EXCLUDED.verse_timings
	`

	totalJobs := len(reciters) * len(chapters)
	jobs := make(chan AudioJob, totalJobs)
	var successCount atomic.Int64
	var firstErr atomic.Value

	for _, r := range reciters {
		for _, c := range chapters {
			jobs <- AudioJob{
				ReciterID:   r.ID,
				ReciterName: r.Name,
				SurahID:     c.ID,
				SurahName:   c.NameSimple,
			}
		}
	}
	close(jobs)

	var wg sync.WaitGroup
	for workerID := 1; workerID <= concurrency; workerID++ {
		wg.Add(1)
		go func(wID int) {
			defer wg.Done()
			for job := range jobs {
				select {
				case <-ctx.Done():
					return
				default:
				}

				bar.SetStatus(fmt.Sprintf("[Worker #%02d] Fetching Reciter %d Surah %03d (%s)...", wID, job.ReciterID, job.SurahID, job.SurahName))

				url := fmt.Sprintf("https://api.qurancdn.com/api/qdc/audio/reciters/%d/audio_files?chapter=%d&segments=true", job.ReciterID, job.SurahID)

				var at AudioTimingResponse
				err := fetchJSON(ctx, client, url, &at)

				if err != nil || len(at.AudioFiles) == 0 {
					bar.Update(fmt.Sprintf("[Worker #%02d] ⚠️ Skip Reciter %d Surah %03d", wID, job.ReciterID, job.SurahID))
					continue
				}

				file := at.AudioFiles[0]
				timingsJSON, err := json.Marshal(file.VerseTimings)
				if err != nil {
					bar.Update(fmt.Sprintf("[Worker #%02d] ⚠️ Error JSON Reciter %d Surah %03d", wID, job.ReciterID, job.SurahID))
					continue
				}

				_, err = pool.Exec(ctx, query, job.ReciterID, job.SurahID, file.AudioURL, file.Duration, timingsJSON)
				if err != nil {
					firstErr.Store(fmt.Errorf("insert audio timing reciter %d surah %d: %w", job.ReciterID, job.SurahID, err))
					return
				}

				successCount.Add(1)
				bar.Update(fmt.Sprintf("[Worker #%02d] ✓ Reciter %d Surah %03d (%s)", wID, job.ReciterID, job.SurahID, job.SurahName))
			}
		}(workerID)
	}

	wg.Wait()

	if val := firstErr.Load(); val != nil {
		return 0, val.(error)
	}

	return successCount.Load(), nil
}
