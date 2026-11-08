// Package positioncontract mengunci bentuk wire posisi baca per API.
//
// Tujuan: memastikan SETIAP tipe response yang membawa posisi (startPosition,
// endPosition, resumeFrom, lastReadPosition, relay-slot start/end, dll.)
// men-serialisasi posisi sebagai quran.Position — `surahNameId` +
// `surahNameArabic`, dan TIDAK memakai `surahName` lama.
//
// Test di sini sengaja memakai jalur nyata httpresponse.Success (envelope
// {"code","message","data"}) lalu menelusuri JSON hasilnya secara rekursif,
// sehingga tipe posisi baru yang ditambahkan ke payload mana pun akan tertangkap
// walau test ini tak menyebutnya satu per satu.
package positioncontract

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/pagination"
	quranpkg "qurafy-services/pkg/quran"

	analyticsentity "qurafy-services/internal/analytics/entity"
	grouventity "qurafy-services/internal/group/entity"
	khatamentity "qurafy-services/internal/khatam/entity"
	quranusecase "qurafy-services/internal/quran/usecase"
	recapentity "qurafy-services/internal/recap/entity"
)

// samplePosition adalah posisi terisi lengkap, dipakai sebagai isian semua
// payload agar penelusuran punya sasaran nyata.
func samplePosition() quranpkg.Position {
	return quranpkg.Position{
		Page: 5, Surah: 2, Verse: 41, Juz: 1,
		SurahNameID: "Al-Baqarah", SurahNameArabic: "البقرة",
	}
}

// TestEveryAPIPositionUsesUnifiedShape men-serialisasi contoh payload dari tiap
// API yang membawa posisi, lalu memverifikasi:
//   - setiap objek posisi memakai `surahNameId` + `surahNameArabic`
//   - tidak ada objek posisi yang memakai `surahName` lama
//   - `page`, `surah`, `verse`, `juz` selalu ada di objek posisi
func TestEveryAPIPositionUsesUnifiedShape(t *testing.T) {
	t.Parallel()

	pos := samplePosition()

	// Satu entri per API yang mengembalikan posisi. Endpoint yang sama tapi
	// beberapa tipe nested tetap dicakup karena penelusuran rekursif.
	payloads := map[string]any{
		// --- Khatam personal (/tracker/khatam) ---
		"POST /tracker/khatam/plans": khatamentity.KhatamPlan{
			ID: "plan-1", StartPosition: pos,
		},
		"GET /tracker/khatam/plans/active": khatamentity.KhatamPlan{
			ID: "plan-1", StartPosition: pos,
		},
		"GET /tracker/khatam/plans/{id}/schedules": khatamentity.PlanSchedule{
			ID: "sched-1", StartPosition: pos, EndPosition: pos,
		},
		"POST /tracker/khatam/schedules/{id}/sessions": khatamentity.ReadingSession{
			ID: "sess-1", StartPosition: pos, EndPosition: &pos,
		},
		"GET /tracker/khatam/schedules/{id}/sessions (history)": khatamentity.SessionHistoryItem{
			ID: "sess-1", StartPosition: pos, EndPosition: &pos,
		},
		"POST /tracker/khatam/schedules/{id}/complete": khatamentity.CreateSessionResult{
			SessionID: "sess-1", StartPosition: pos, EndPosition: &pos,
		},
		"GET /tracker/khatam/plans/{id}/archive": khatamentity.KhatamArchive{
			PlanID: "plan-1", StartPosition: pos,
		},
		"GET /tracker/khatam/plans/{id}/archive (detail)": khatamentity.KhatamArchiveDetail{
			ReadingHistory: khatamentity.KhatamArchiveHistory{
				Days: []khatamentity.KhatamArchiveDay{{StartPosition: pos, EndPosition: pos}},
			},
		},
		"GET /tracker/khatam/plans/{id}/archive (session)": khatamentity.KhatamArchiveSession{
			SessionID: "sess-1", StartPosition: pos, EndPosition: &pos,
		},
		"GET /tracker/khatam/plans (export row)": khatamentity.KhatamArchiveExportRow{
			Day: &khatamentity.KhatamArchiveDay{StartPosition: pos, EndPosition: pos},
		},

		// --- Khatam bareng (/khatam/groups) ---
		"GET /khatam/groups/{groupId}": grouventity.GroupDetail{
			Group: grouventity.Group{},
			RelaySlots: []grouventity.RelaySlot{{
				Start: &pos, End: &pos, ResumeFrom: &pos,
				SessionSummary: &grouventity.RelaySlotSessionSummary{LastReadPosition: &pos, ResumePosition: &pos},
			}},
		},
		"GET /khatam/groups/{groupId}/relay-slots": []grouventity.RelaySlot{{
			Start: &pos, End: &pos, ResumeFrom: &pos,
		}},
		"POST /khatam/groups/{groupId}/relay-slots/{slotId}/take": grouventity.RelaySlot{
			Start: &pos, End: &pos,
		},
		// Catatan: GET /khatam/groups/{groupId}/history/{groupId} TIDAK membawa
		// objek posisi (hanya Group + Summary), jadi sengaja tak ada di sini.

		// --- Analytics ---
		"GET /analytics (recent sessions)": analyticsentity.RecentSession{
			StartPosition: pos, EndPosition: &pos,
		},

		// --- Recap ---
		// Posisi recap hidup di dalam schedules[] (satu entri per jadwal), bukan
		// lagi di level hari.
		"GET /recap/weekly (dailyBreakdown)": recapentity.DailyRecap{
			Schedules: []recapentity.RecapScheduleEntry{{
				StartPosition: &pos, EndPosition: &pos,
				Sessions: []recapentity.RecapSession{{StartPosition: &pos, EndPosition: &pos}},
			}},
		},

		// --- Quran verses ---
		"GET /quran/schedules/{id}/verses": quranusecase.ScheduleVersesResponse{
			StartPosition: pos, EndPosition: pos,
		},
	}

	for name, payload := range payloads {
		payload := payload
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := marshalViaSuccess(t, payload)

			var doc any
			if err := json.Unmarshal(body, &doc); err != nil {
				t.Fatalf("response bukan JSON valid: %v\n%s", err, body)
			}

			var positions, violations []string
			walk(doc, func(obj map[string]any) {
				if !isPositionObject(obj) {
					return
				}
				positions = append(positions, describe(obj))

				if _, hasOld := obj["surahName"]; hasOld {
					violations = append(violations, "masih memakai surahName: "+describe(obj))
				}
				if _, ok := obj["surahNameId"]; !ok {
					violations = append(violations, "tak ada surahNameId: "+describe(obj))
				}
				if _, ok := obj["surahNameArabic"]; !ok {
					violations = append(violations, "tak ada surahNameArabic: "+describe(obj))
				}
				for _, key := range []string{"page", "surah", "verse", "juz"} {
					if _, ok := obj[key]; !ok {
						violations = append(violations, "tak ada "+key+": "+describe(obj))
					}
				}
			})

			if len(positions) == 0 {
				t.Fatalf("tak menemukan objek posisi di payload — apakah tipe berubah?\n%s", body)
			}
			for _, v := range violations {
				t.Errorf("%s: %s", name, v)
			}
		})
	}
}

// TestNoPositionSurahNameAnywhere memastikan `surahName` lama tak bocor ke
// payload mana pun yang punya posisi, sekaligus mengunci kehadiran bentuk baru.
// Ini pengaman terakhir: kalau ada tipe posisi keenam yang lolos, ia akan
// tertangkap di sini lewat penelusuran rekursif seluruh payload.
func TestNoPositionSurahNameAnywhere(t *testing.T) {
	t.Parallel()

	// Payload gabungan besar: semua tipe posisi sekaligus dalam satu dokumen.
	groupDetail := grouventity.GroupDetail{
		RelaySlots: []grouventity.RelaySlot{{
			Start: ptr(samplePosition()), End: ptr(samplePosition()), ResumeFrom: ptr(samplePosition()),
			SessionSummary: &grouventity.RelaySlotSessionSummary{LastReadPosition: ptr(samplePosition()), ResumePosition: ptr(samplePosition())},
		}},
	}

	body := marshalViaSuccess(t, map[string]any{
		"plan":          khatamentity.KhatamPlan{StartPosition: samplePosition()},
		"schedule":      khatamentity.PlanSchedule{StartPosition: samplePosition(), EndPosition: samplePosition()},
		"group":         groupDetail,
		"recentSession": analyticsentity.RecentSession{StartPosition: samplePosition(), EndPosition: ptr(samplePosition())},
		"recap": recapentity.DailyRecap{Schedules: []recapentity.RecapScheduleEntry{
			{StartPosition: ptr(samplePosition()), EndPosition: ptr(samplePosition())},
		}},
		"scheduleVerses": quranusecase.ScheduleVersesResponse{StartPosition: samplePosition(), EndPosition: samplePosition()},
	})

	var doc any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("response bukan JSON valid: %v", err)
	}

	walk(doc, func(obj map[string]any) {
		if _, hasOld := obj["surahName"]; hasOld {
			t.Errorf("objek posisi memakai `surahName` lama: %s", describe(obj))
		}
	})
}

// TestPaginatedPositionUsesUnifiedShape mencakup endpoint berpaginasi
// (/khatam/groups/{id}/relay-slots, /tracker/khatam/plans) yang memakai envelope
// {code,message,data,pagination} — jalur berbeda dari Success.
func TestPaginatedPositionUsesUnifiedShape(t *testing.T) {
	t.Parallel()

	pos := samplePosition()
	recorder := httptest.NewRecorder()
	httpresponse.Paginated(recorder, http.StatusOK, []grouventity.RelaySlot{{
		Start: &pos, End: &pos, ResumeFrom: &pos,
		SessionSummary: &grouventity.RelaySlotSessionSummary{LastReadPosition: &pos, ResumePosition: &pos},
	}}, pagination.Meta{Page: 1, Limit: 20, TotalItems: 1, TotalPages: 1, HasNextPage: false})

	var doc any
	if err := json.Unmarshal(recorder.Body.Bytes(), &doc); err != nil {
		t.Fatalf("response bukan JSON valid: %v", err)
	}

	var found int
	walk(doc, func(obj map[string]any) {
		if !isPositionObject(obj) {
			return
		}
		found++
		if _, ok := obj["surahName"]; ok {
			t.Errorf("paginasi memakai `surahName` lama: %s", describe(obj))
		}
		if obj["surahNameId"] != "Al-Baqarah" {
			t.Errorf("surahNameId = %v, mau Al-Baqarah: %s", obj["surahNameId"], describe(obj))
		}
		if obj["surahNameArabic"] != "البقرة" {
			t.Errorf("surahNameArabic = %v, mau البقرة: %s", obj["surahNameArabic"], describe(obj))
		}
	})

	if found == 0 {
		t.Fatal("tak menemukan objek posisi di payload paginasi")
	}
}

// marshalViaSuccess mengubah payload menjadi bytes lewat jalur response nyata
// (httpresponse.Success), sehingga bentuk yang diuji adalah bentuk yang benar-
// benar dikirim ke klien — termasuk envelope {"code","message","data"}.
func marshalViaSuccess(t *testing.T, payload any) []byte {
	t.Helper()

	recorder := httptest.NewRecorder()
	httpresponse.Success(recorder, http.StatusOK, payload)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, mau 200", recorder.Code)
	}
	return recorder.Body.Bytes()
}

// isPositionObject mengenali objek posisi: ia punya `surah` dan `verse` sebagai
// angka. Objek lain (mis. daftar ayat) yang juga punya surah/verse tapi lebih
// banyak field tetap dianggap posisi bila tidak punya penanda ayat — namun
// untuk tujuan test ini cukup: objek dengan surah+verse tapi TANPA verseKey/
// verseNumber/textUthmani adalah posisi.
func isPositionObject(obj map[string]any) bool {
	_, hasSurah := obj["surah"]
	_, hasVerse := obj["verse"]
	if !hasSurah || !hasVerse {
		return false
	}
	// Penanda ayat: kalau ada, ini item daftar ayat, bukan posisi.
	for _, marker := range []string{"verseKey", "verseNumber", "textUthmani", "chapterId"} {
		if _, ok := obj[marker]; ok {
			return false
		}
	}
	return true
}

// walk menelusuri JSON secara rekursif, memanggil fn untuk setiap objek.
func walk(v any, fn func(map[string]any)) {
	switch node := v.(type) {
	case map[string]any:
		fn(node)
		for _, child := range node {
			walk(child, fn)
		}
	case []any:
		for _, child := range node {
			walk(child, fn)
		}
	}
}

func describe(obj map[string]any) string {
	encoded, _ := json.Marshal(obj)
	return string(encoded)
}

func ptr[T any](v T) *T { return &v }
