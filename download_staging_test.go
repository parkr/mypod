package mypod

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/parkr/radar"
)

// listDir returns the names in dir, sorted.
func listDir(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// stagingDirWithPartialFile makes a staging dir, as a download in progress
// would, last changed at modTime.
func stagingDirWithPartialFile(t *testing.T, storage, name string, modTime time.Time) {
	t.Helper()
	dir := filepath.Join(storage, name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "partial.m4a"), []byte("par"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(dir, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func TestCreate_StagingDirs(t *testing.T) {
	fakeYtdlp(t)
	storage := newStorage(t)
	// One left by a crash, and one of a download that is still running.
	stagingDirWithPartialFile(t, storage, ".incoming-crashed", time.Now().Add(-2*time.Hour))
	stagingDirWithPartialFile(t, storage, ".incoming-running", time.Now())

	ds := NewDownloadService(storage, nil)
	if err := ds.Create(context.Background(), radar.RadarItem{URL: "https://example.com"}); err != nil {
		t.Fatal(err)
	}

	// Only this download's episode is published, and only the running
	// download's staging dir is left.
	if actual, expected := listDir(t, filepath.Join(storage, "files")), []string{"It's an Episode [abc].m4a"}; !slices.Equal(actual, expected) {
		t.Fatalf("expected files/ to hold %v, got %v", expected, actual)
	}
	if actual, expected := listDir(t, storage), []string{".incoming-running", "files", "images"}; !slices.Equal(actual, expected) {
		t.Fatalf("expected storage to hold %v, got %v", expected, actual)
	}
}

func TestCreate_RemovesStagingDirWhenDownloadFails(t *testing.T) {
	// A yt-dlp that stages a partial file, then fails.
	bin := t.TempDir()
	script := `#!/bin/sh
while [ "$1" != --exec ]; do shift; done
staging=$(printf '%s' "$2" | sed 's/.*mv {} "\([^"]*\)".*/\1/')
echo par > "$staging/partial.m4a"
exit 1
`
	if err := os.WriteFile(filepath.Join(bin, "yt-dlp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	storage := newStorage(t)

	ds := NewDownloadService(storage, nil)
	if err := ds.Create(context.Background(), radar.RadarItem{URL: "https://example.com"}); err == nil {
		t.Fatal("expected the download to fail")
	}
	if actual, expected := listDir(t, storage), []string{"files", "images"}; !slices.Equal(actual, expected) {
		t.Fatalf("expected storage to hold %v, got %v", expected, actual)
	}
}
