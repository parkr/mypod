package mypod

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDurationCache(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "episode.m4a")
	reads := 0
	cache := newDurationCache()
	cache.read = func(ctx context.Context, filePath string) (time.Duration, error) {
		reads++
		return time.Duration(reads) * time.Minute, nil
	}
	expect := func(content string, expected time.Duration) {
		t.Helper()
		if err := os.WriteFile(filePath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		// Fix the modified time, so only the size tells the versions apart.
		if err := os.Chtimes(filePath, time.Unix(1, 0), time.Unix(1, 0)); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filePath)
		if err != nil {
			t.Fatal(err)
		}
		if actual, err := cache.get(filePath, info); err != nil || actual != expected {
			t.Fatalf("expected %s, got: %s (error: %v)", expected, actual, err)
		}
	}

	expect("audio", 1*time.Minute)
	expect("audio", 1*time.Minute)
	expect("longer audio", 2*time.Minute)
}
