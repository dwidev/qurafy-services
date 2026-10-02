package usecase

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/pagination"
	quranpkg "qurafy-services/pkg/quran"
)

var errKhatamArchiveNotFound = apperror.New("KHATAM_ARCHIVE_NOT_FOUND", "khatam archive was not found", 404)
var errArchiveShareProRequired = apperror.ErrArchiveShareProRequired

func (s *Service) ListArchives(ctx context.Context, userID string, params pagination.Params) ([]entity.KhatamArchive, pagination.Meta, error) {
	archives, total, err := s.plans.ListArchives(ctx, userID, params.Limit, params.Offset())
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	for i := range archives {
		archives[i] = enrichArchive(archives[i])
	}

	return archives, pagination.NewMeta(params, total), nil
}

func (s *Service) Archive(ctx context.Context, userID, planID string) (entity.KhatamArchiveDetail, error) {
	detail, found, err := s.plans.FindArchiveDetail(ctx, userID, planID)
	if err != nil {
		return entity.KhatamArchiveDetail{}, err
	}
	if !found {
		return entity.KhatamArchiveDetail{}, errKhatamArchiveNotFound
	}

	detail.Archive = enrichArchive(detail.Archive)
	return detail, nil
}

func (s *Service) ExportArchives(ctx context.Context, userID string) ([]byte, error) {
	tier, err := s.tiers.Tier(ctx, userID)
	if err != nil {
		return nil, err
	}
	if tier != entitlement.TierPro {
		return nil, apperror.ErrArchiveExportProRequired
	}

	rows, err := s.plans.ExportArchiveHistory(ctx, userID)
	if err != nil {
		return nil, err
	}

	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	header := []string{
		"planId", "title", "startPage", "startSurah", "startVerse", "startJuz", "startSource", "startDate", "completedAt", "totalDays", "totalReadingSeconds", "pagesRead", "startingSurahNumber", "startingSurahName", "adjustmentCount",
		"scheduledDate", "dayNumber", "scheduleStatus", "scheduleStartPage", "scheduleStartSurah", "scheduleStartVerse", "scheduleStartJuz", "scheduleEndPage", "scheduleEndSurah", "scheduleEndVerse", "scheduleEndJuz",
		"sessionId", "sessionNumber", "startedAt", "endedAt", "sessionStartPage", "sessionStartSurah", "sessionStartVerse", "sessionStartJuz", "sessionEndPage", "sessionEndSurah", "sessionEndVerse", "sessionEndJuz", "durationSeconds",
	}
	if err := writer.Write(header); err != nil {
		return nil, err
	}

	for _, item := range rows {
		archive := enrichArchive(item.Archive)
		adjustmentCount := ""
		if archive.AdjustmentCount != nil {
			adjustmentCount = strconv.Itoa(*archive.AdjustmentCount)
		}
		row := []string{
			archive.PlanID, safeCSVText(archive.Title), strconv.Itoa(archive.StartPosition.Page), strconv.Itoa(archive.StartPosition.Surah), strconv.Itoa(archive.StartPosition.Verse), strconv.Itoa(archive.StartPosition.Juz), string(archive.StartSource), archive.StartDate, archive.CompletedAt.Format(time.RFC3339), strconv.Itoa(archive.TotalDays), strconv.Itoa(archive.TotalReadingSeconds), strconv.Itoa(archive.PagesRead), strconv.Itoa(archive.StartingSurah.Number), safeCSVText(archive.StartingSurah.Name), adjustmentCount,
		}
		row = appendArchiveDayCSV(row, item.Day)
		row = appendArchiveSessionCSV(row, item.Session)
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return output.Bytes(), nil
}

func appendArchiveDayCSV(row []string, day *entity.KhatamArchiveDay) []string {
	if day == nil {
		return append(row, "", "", "", "", "", "", "", "", "", "", "")
	}
	status := ""
	if day.Status != nil {
		status = string(*day.Status)
	}
	return append(row,
		day.ScheduledDate, strconv.Itoa(day.DayNumber), status,
		strconv.Itoa(day.StartPosition.Page), strconv.Itoa(day.StartPosition.Surah), strconv.Itoa(day.StartPosition.Verse), strconv.Itoa(day.StartPosition.Juz),
		strconv.Itoa(day.EndPosition.Page), strconv.Itoa(day.EndPosition.Surah), strconv.Itoa(day.EndPosition.Verse), strconv.Itoa(day.EndPosition.Juz),
	)
}

func appendArchiveSessionCSV(row []string, session *entity.KhatamArchiveSession) []string {
	if session == nil {
		return append(row, "", "", "", "", "", "", "", "", "", "", "", "", "")
	}
	endedAt := ""
	if session.EndedAt != nil {
		endedAt = session.EndedAt.Format(time.RFC3339)
	}
	duration := ""
	if session.DurationSeconds != nil {
		duration = strconv.Itoa(*session.DurationSeconds)
	}
	var endPosition entity.ReadingPosition
	if session.EndPosition != nil {
		endPosition = *session.EndPosition
	}
	return append(row,
		session.SessionID, strconv.Itoa(session.SessionNumber), session.StartedAt.Format(time.RFC3339), endedAt,
		strconv.Itoa(session.StartPosition.Page), strconv.Itoa(session.StartPosition.Surah), strconv.Itoa(session.StartPosition.Verse), strconv.Itoa(session.StartPosition.Juz),
		optionalPosition(endPosition.Page, session.EndPosition != nil), optionalPosition(endPosition.Surah, session.EndPosition != nil), optionalPosition(endPosition.Verse, session.EndPosition != nil), optionalPosition(endPosition.Juz, session.EndPosition != nil), duration,
	)
}

func optionalPosition(value int, exists bool) string {
	if !exists {
		return ""
	}
	return strconv.Itoa(value)
}

func (s *Service) ArchiveShareSummary(ctx context.Context, userID, planID string) (entity.KhatamArchiveShareSummary, error) {
	tier, err := s.tiers.Tier(ctx, userID)
	if err != nil {
		return entity.KhatamArchiveShareSummary{}, errArchiveShareProRequired
	}
	if tier != entitlement.TierPro {
		return entity.KhatamArchiveShareSummary{}, errArchiveShareProRequired
	}

	detail, err := s.Archive(ctx, userID, planID)
	if err != nil {
		return entity.KhatamArchiveShareSummary{}, err
	}
	archive := detail.Archive

	return entity.KhatamArchiveShareSummary{
		StartDate:           archive.StartDate,
		CompletedAt:         archive.CompletedAt,
		TotalDays:           archive.TotalDays,
		TotalReadingSeconds: archive.TotalReadingSeconds,
		PagesRead:           archive.PagesRead,
		StartingSurah:       archive.StartingSurah,
	}, nil
}

func enrichArchive(archive entity.KhatamArchive) entity.KhatamArchive {
	archive.StartingSurah.Name = quranpkg.SurahByNumber(archive.StartingSurah.Number).NameEn
	return archive
}

func safeCSVText(value string) string {
	trimmed := strings.TrimLeft(value, "\t\r\n ")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}
