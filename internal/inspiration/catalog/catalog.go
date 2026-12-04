// Package catalog owns the embedded inspiration categories. The seed is part of
// the binary, so a typo in a verse key or a missing translation field fails at
// startup instead of reaching the reader as an empty card.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"qurafy-services/internal/inspiration/entity"
	quranpkg "qurafy-services/pkg/quran"
)

//go:embed categories.json
var seed []byte

// CategoryCount and VersesPerCategory are the shape the app renders. They are
// pinned here so an accidental catalog edit fails loudly.
const (
	CategoryCount     = 12
	VersesPerCategory = 10
)

// Load parses and validates the embedded catalog.
func Load() ([]entity.Category, error) {
	var categories []entity.Category
	if err := json.Unmarshal(seed, &categories); err != nil {
		return nil, fmt.Errorf("inspiration catalog: parse: %w", err)
	}

	if err := Validate(categories); err != nil {
		return nil, err
	}

	return categories, nil
}

// Validate checks the structure and every verse reference.
func Validate(categories []entity.Category) error {
	if len(categories) != CategoryCount {
		return fmt.Errorf("inspiration catalog: %d categories, want %d", len(categories), CategoryCount)
	}

	seenSlug := make(map[string]struct{}, len(categories))
	seenVerse := make(map[string]string)

	for _, category := range categories {
		if err := validateCategory(category, seenSlug); err != nil {
			return err
		}

		for _, key := range category.Verses {
			if owner, exists := seenVerse[key]; exists {
				return fmt.Errorf("inspiration catalog: verse %s is used by both %s and %s", key, owner, category.Slug)
			}
			seenVerse[key] = category.Slug
		}
	}

	return nil
}

func validateCategory(category entity.Category, seenSlug map[string]struct{}) error {
	if strings.TrimSpace(category.Slug) == "" {
		return fmt.Errorf("inspiration catalog: empty slug")
	}

	if _, exists := seenSlug[category.Slug]; exists {
		return fmt.Errorf("inspiration catalog: duplicate slug %q", category.Slug)
	}
	seenSlug[category.Slug] = struct{}{}

	if strings.TrimSpace(category.Title.ID) == "" || strings.TrimSpace(category.Title.EN) == "" {
		return fmt.Errorf("inspiration catalog: %s needs title in id and en", category.Slug)
	}

	if strings.TrimSpace(category.Description.ID) == "" || strings.TrimSpace(category.Description.EN) == "" {
		return fmt.Errorf("inspiration catalog: %s needs description in id and en", category.Slug)
	}

	if strings.TrimSpace(category.Cover) == "" {
		return fmt.Errorf("inspiration catalog: %s needs a cover key", category.Slug)
	}

	if len(category.Verses) != VersesPerCategory {
		return fmt.Errorf("inspiration catalog: %s has %d verses, want %d", category.Slug, len(category.Verses), VersesPerCategory)
	}

	for _, key := range category.Verses {
		if err := validateVerseKey(key); err != nil {
			return fmt.Errorf("inspiration catalog: %s: %w", category.Slug, err)
		}
	}

	return nil
}

func validateVerseKey(key string) error {
	surahPart, versePart, found := strings.Cut(key, ":")
	if !found || strings.Contains(versePart, ":") {
		return fmt.Errorf("verse %q is not surah:ayah", key)
	}

	surah, err := strconv.Atoi(surahPart)
	if err != nil {
		return fmt.Errorf("verse %q has a non-numeric surah", key)
	}

	verse, err := strconv.Atoi(versePart)
	if err != nil {
		return fmt.Errorf("verse %q has a non-numeric ayah", key)
	}

	if _, err := quranpkg.GlobalVerseIndex(surah, verse); err != nil {
		return fmt.Errorf("verse %q: %w", key, err)
	}

	return nil
}

// AllVerseKeys returns every key once, in catalog order. Startup validation
// uses it for one database lookup.
func AllVerseKeys(categories []entity.Category) []string {
	keys := make([]string, 0, len(categories)*VersesPerCategory)
	for _, category := range categories {
		keys = append(keys, category.Verses...)
	}

	return keys
}
