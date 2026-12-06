package cacheversion

import (
	"context"
	"testing"
	"time"
)

type fakeStore struct {
	values map[string]string
	incrs  int
}

func (f *fakeStore) Get(_ context.Context, key string) (string, bool, error) {
	value, found := f.values[key]
	return value, found, nil
}

func (f *fakeStore) Incr(_ context.Context, key string, _ time.Duration) (int64, error) {
	f.incrs++
	f.values[key] = "1"
	return 1, nil
}

func TestCurrent(t *testing.T) {
	if got := Current(context.Background(), nil); got != "0" {
		t.Errorf("nil store = %q, want 0", got)
	}

	store := &fakeStore{values: map[string]string{}}
	if got := Current(context.Background(), store); got != "0" {
		t.Errorf("missing key = %q, want 0", got)
	}

	store.values[Key] = "7"
	if got := Current(context.Background(), store); got != "7" {
		t.Errorf("stored version = %q, want 7", got)
	}
}

func TestBump(t *testing.T) {
	store := &fakeStore{values: map[string]string{}}

	if err := Bump(context.Background(), store); err != nil {
		t.Fatalf("Bump: %v", err)
	}

	if store.incrs != 1 {
		t.Errorf("incrs = %d, want 1", store.incrs)
	}
}
