package jsonutil_test

import (
	"encoding/json"
	"testing"

	"qurafy-services/pkg/jsonutil"
)

func TestMergeRaw_Success(t *testing.T) {
	base := json.RawMessage(`{"id":1,"verseNumber":1}`)
	merged, err := jsonutil.MergeRaw(base, map[string]any{
		"surahName": "Al-Fatihah",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var res map[string]any
	if err := json.Unmarshal(merged, &res); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if res["id"] != float64(1) {
		t.Errorf("expected id 1, got %v", res["id"])
	}
	if res["surahName"] != "Al-Fatihah" {
		t.Errorf("expected surahName 'Al-Fatihah', got %v", res["surahName"])
	}
}

func TestMergeRaw_EmptyFields(t *testing.T) {
	base := json.RawMessage(`{"id":1}`)
	merged, err := jsonutil.MergeRaw(base, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(merged) != string(base) {
		t.Errorf("expected %s, got %s", string(base), string(merged))
	}
}

func TestMergeRaw_EmptyBase(t *testing.T) {
	merged, err := jsonutil.MergeRaw(nil, map[string]any{"name": "test"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var res map[string]any
	if err := json.Unmarshal(merged, &res); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}
	if res["name"] != "test" {
		t.Errorf("expected name 'test', got %v", res["name"])
	}
}
