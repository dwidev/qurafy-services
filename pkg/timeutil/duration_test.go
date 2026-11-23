package timeutil_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"qurafy-services/pkg/timeutil"
)

// TestNewDuration_ThreeUnitsStayConsistent locks the rounding contract between
// the three fields. Hours is derived from Minutes (not Seconds) so the two can
// never disagree — e.g. 3540s must render "59 menit" AND "1.0 jam", never
// "59 menit" with "0.9 jam".
func TestNewDuration_ThreeUnitsStayConsistent(t *testing.T) {
	cases := []struct {
		seconds     int
		wantMinutes int
		wantHours   float64
	}{
		{0, 0, 0},
		{-5, 0, 0},
		{1, 0, 0},  // below the old minimum-1-minute rule
		{6, 0, 0},  // the regression sample
		{29, 0, 0}, // still 0 minutes, but Seconds keeps the activity
		{30, 1, 0}, // rounds up at the halfway mark
		{59, 1, 0},
		{60, 1, 0},
		{90, 2, 0},     // 1.5 → 2
		{600, 10, 0.2}, // docs/core/api-contract.md sample (was mis-documented as 0.3)
		{3540, 59, 1.0},
		{3600, 60, 1.0},
	}

	for _, tc := range cases {
		got := timeutil.NewDuration(tc.seconds)
		if got.Seconds != max(tc.seconds, 0) {
			t.Errorf("NewDuration(%d).Seconds = %d", tc.seconds, got.Seconds)
		}
		if got.Minutes != tc.wantMinutes {
			t.Errorf("NewDuration(%d).Minutes = %d, want %d", tc.seconds, got.Minutes, tc.wantMinutes)
		}
		if math.Abs(got.Hours-tc.wantHours) > 0.0001 {
			t.Errorf("NewDuration(%d).Hours = %v, want %v", tc.seconds, got.Hours, tc.wantHours)
		}
	}
}

// TestNewDuration_NoMinimumOneMinute is the explicit guard for the removed rule.
// A 6-second reading must stay 0 minutes so that summing days cannot inflate the
// total; clients detect short activity via Seconds > 0.
func TestNewDuration_NoMinimumOneMinute(t *testing.T) {
	d := timeutil.NewDuration(6)
	if d.Minutes != 0 {
		t.Fatalf("6s must be 0 minutes, got %d — the minimum-1-minute rule is back", d.Minutes)
	}
	if d.Seconds != 6 {
		t.Fatalf("6s must keep Seconds=6 so short activity stays detectable, got %d", d.Seconds)
	}
}

// TestNoDuplicateDurationDefinition enforces the "one type, one function" rule
// across the whole module.
//
// Two things are forbidden outside pkg/timeutil:
//
//  1. `type X struct` named Duration — a second shape can drift in field names
//     or rounding, which is exactly the bug this refactor removed.
//  2. `func NewDuration` — a second constructor, same risk.
//
// Aliases (`type Duration = timeutil.Duration`) and var aliases are allowed and
// expected: they keep the domain-facing name without duplicating logic.
func TestNoDuplicateDurationDefinition(t *testing.T) {
	root := moduleRoot(t)

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			// Skip noise that never holds production declarations.
			if name == ".git" || name == "node_modules" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if filepath.ToSlash(rel) == "pkg/timeutil/duration.go" {
			return nil // the single allowed home
		}

		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			return nil // let the compiler report malformed files
		}

		ast.Inspect(file, func(n ast.Node) bool {
			switch decl := n.(type) {
			case *ast.TypeSpec:
				// Assigning a type alias (Type != nil) is fine; a fresh struct is not.
				if decl.Name.Name == "Duration" && decl.Assign == 0 {
					t.Errorf("%s: duplicate `type Duration struct`; alias timeutil.Duration instead", rel)
				}
			case *ast.FuncDecl:
				if decl.Name.Name == "NewDuration" && decl.Recv == nil {
					t.Errorf("%s: duplicate `func NewDuration`; call timeutil.NewDuration instead", rel)
				}
			}
			return true
		})

		return nil
	})
	if err != nil {
		t.Fatalf("walk failed: %v", err)
	}
}

// moduleRoot walks up from the test's working directory until it finds go.mod.
func moduleRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}
