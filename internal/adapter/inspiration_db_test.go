package adapter_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/internal/adapter"
	inspirationcatalog "qurafy-services/internal/inspiration/catalog"
	quranrepo "qurafy-services/internal/quran/repository"
)

// TestInspirationCatalogExistsInQuranDB is the seed-to-database check. It is
// skipped when no database is configured, so unit CI stays self-contained; the
// startup validation in the container runs the same comparison on every boot.
func TestInspirationCatalogExistsInQuranDB(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not set")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	categories, err := inspirationcatalog.Load()
	if err != nil {
		t.Fatalf("catalog.Load: %v", err)
	}

	reader := adapter.NewInspirationVerseReader(quranrepo.NewQuranRepository(pool))
	keys := inspirationcatalog.AllVerseKeys(categories)

	records, err := reader.ListVersesByKeys(ctx, keys)
	if err != nil {
		t.Fatalf("ListVersesByKeys: %v", err)
	}

	if len(records) != len(keys) {
		t.Fatalf("resolved %d verses, want %d", len(records), len(keys))
	}

	for _, record := range records {
		if record.TranslationID == "" || record.TranslationEN == "" {
			t.Errorf("verse %s is missing a translation (id=%q en=%q)", record.VerseKey, record.TranslationID, record.TranslationEN)
		}
	}
}
