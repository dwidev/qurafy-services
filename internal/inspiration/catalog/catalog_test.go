package catalog

import (
	"testing"

	"qurafy-services/internal/inspiration/entity"
)

func validCategories(t *testing.T) []entity.Category {
	t.Helper()

	categories, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	return categories
}

func TestLoadValidCatalog(t *testing.T) {
	categories := validCategories(t)

	if len(categories) != CategoryCount {
		t.Fatalf("categories = %d, want %d", len(categories), CategoryCount)
	}

	seen := make(map[string]struct{})
	for _, category := range categories {
		if len(category.Verses) != VersesPerCategory {
			t.Errorf("%s has %d verses, want %d", category.Slug, len(category.Verses), VersesPerCategory)
		}

		for _, key := range category.Verses {
			if _, exists := seen[key]; exists {
				t.Errorf("verse %s appears twice", key)
			}
			seen[key] = struct{}{}
		}
	}

	if len(seen) != CategoryCount*VersesPerCategory {
		t.Errorf("unique verses = %d, want %d", len(seen), CategoryCount*VersesPerCategory)
	}
}

func TestValidateRejectsBrokenCatalogs(t *testing.T) {
	cases := map[string]func([]entity.Category){
		"missing category": func(categories []entity.Category) {
			_ = categories
		},
		"duplicate slug": func(categories []entity.Category) {
			categories[1].Slug = categories[0].Slug
		},
		"missing english title": func(categories []entity.Category) {
			categories[0].Title.EN = ""
		},
		"missing description": func(categories []entity.Category) {
			categories[0].Description.ID = ""
		},
		"empty cover": func(categories []entity.Category) {
			categories[0].Cover = " "
		},
		"wrong verse count": func(categories []entity.Category) {
			categories[0].Verses = categories[0].Verses[:9]
		},
		"bad key format": func(categories []entity.Category) {
			categories[0].Verses[0] = "2-153"
		},
		"verse out of range": func(categories []entity.Category) {
			categories[0].Verses[0] = "2:999"
		},
		"duplicate verse across categories": func(categories []entity.Category) {
			categories[1].Verses[0] = categories[0].Verses[0]
		},
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			categories := validCategories(t)
			if name == "missing category" {
				categories = categories[:len(categories)-1]
			} else {
				mutate(categories)
			}

			if err := Validate(categories); err == nil {
				t.Fatal("expected validation to fail")
			}
		})
	}
}
