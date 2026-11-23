package database

import "testing"

func TestHasPoolParam(t *testing.T) {
	cases := []struct {
		url  string
		want bool
	}{
		{"postgres://user:pass@localhost:5432/db", false},
		{"postgres://user:pass@localhost:5432/db?sslmode=disable", false},
		{"postgres://user:pass@localhost:5432/db?pool_max_conns=40", true},
		{"postgres://user:pass@localhost:5432/db?sslmode=disable&pool_max_conns=40", true},
	}

	for _, c := range cases {
		if got := hasPoolParam(c.url, "pool_max_conns"); got != c.want {
			t.Errorf("hasPoolParam(%q) = %v, want %v", c.url, got, c.want)
		}
	}
}
