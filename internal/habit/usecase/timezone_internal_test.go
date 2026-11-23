package usecase

import (
	"context"
	"testing"
)

type stubTimezoneReader struct {
	timezone string
}

func (s stubTimezoneReader) GetTimezone(context.Context, string) (string, error) {
	return s.timezone, nil
}

func TestResolveLocation_Priority(t *testing.T) {
	service := New(nil, stubTimezoneReader{timezone: "Asia/Makassar"})

	if got := service.resolveLocation(context.Background(), "user-1", "Asia/Jayapura").String(); got != "Asia/Jayapura" {
		t.Fatalf("valid header should win, got %s", got)
	}

	if got := service.resolveLocation(context.Background(), "user-1", "").String(); got != "Asia/Makassar" {
		t.Fatalf("empty header should use stored timezone, got %s", got)
	}

	if got := service.resolveLocation(context.Background(), "user-1", "Not/AZone").String(); got != "Asia/Makassar" {
		t.Fatalf("invalid header should be ignored, got %s", got)
	}

	fallback := New(nil, nil)
	if got := fallback.resolveLocation(context.Background(), "user-1", "").String(); got != "Asia/Jakarta" {
		t.Fatalf("no header and no reader should fall back to Asia/Jakarta, got %s", got)
	}
}
