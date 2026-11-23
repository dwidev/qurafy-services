package redis

import (
	"testing"
	"time"
)

func TestOptionsFromURLAppliesTimeouts(t *testing.T) {
	options, err := optionsFromURL("redis://localhost:6379")
	if err != nil {
		t.Fatalf("optionsFromURL: %v", err)
	}

	if options.DialTimeout != defaultDialTimeout {
		t.Errorf("DialTimeout = %v, want %v", options.DialTimeout, defaultDialTimeout)
	}

	if options.ReadTimeout != defaultReadTimeout {
		t.Errorf("ReadTimeout = %v, want %v", options.ReadTimeout, defaultReadTimeout)
	}

	if options.WriteTimeout != defaultWriteTimeout {
		t.Errorf("WriteTimeout = %v, want %v", options.WriteTimeout, defaultWriteTimeout)
	}

	if options.PoolTimeout != defaultPoolTimeout {
		t.Errorf("PoolTimeout = %v, want %v", options.PoolTimeout, defaultPoolTimeout)
	}

	if options.MaxRetries != defaultMaxRetries {
		t.Errorf("MaxRetries = %d, want %d", options.MaxRetries, defaultMaxRetries)
	}
}

func TestOptionsFromURLKeepsOverrides(t *testing.T) {
	options, err := optionsFromURL("redis://localhost:6379?read_timeout=5s&max_retries=4")
	if err != nil {
		t.Fatalf("optionsFromURL: %v", err)
	}

	if options.ReadTimeout != 5*time.Second {
		t.Errorf("ReadTimeout = %v, want 5s", options.ReadTimeout)
	}

	if options.MaxRetries != 4 {
		t.Errorf("MaxRetries = %d, want 4", options.MaxRetries)
	}

	if options.DialTimeout != defaultDialTimeout {
		t.Errorf("DialTimeout = %v, want the default %v", options.DialTimeout, defaultDialTimeout)
	}
}

func TestOptionsFromURLRejectsInvalidURL(t *testing.T) {
	if _, err := optionsFromURL("://nope"); err == nil {
		t.Fatal("expected an error for an unparseable redis url")
	}
}
