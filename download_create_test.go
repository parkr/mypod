package mypod

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/parkr/radar"
)

// fakeYtdlp puts a yt-dlp on PATH that "downloads" an episode and its
// thumbnail, then runs the --exec command on the episode as yt-dlp does.
func fakeYtdlp(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	script := `#!/bin/sh
set -e
while [ "$1" != --exec ]; do shift; done
echo audio > "It's an Episode [abc].m4a"
echo image > "It's an Episode [abc].jpg"
sh -c "$(printf '%s' "$2" | sed "s/{}/\"It's an Episode [abc].m4a\"/g")"
`
	if err := os.WriteFile(filepath.Join(bin, "yt-dlp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// newStorage returns a storage directory with the folders mypod expects.
func newStorage(t *testing.T) string {
	t.Helper()
	storage := t.TempDir()
	for _, dir := range []string{"files", "images"} {
		if err := os.Mkdir(filepath.Join(storage, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return storage
}

func expectFile(t *testing.T, path, expected string) {
	t.Helper()
	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != expected {
		t.Fatalf("%s: expected %q, got %q", path, expected, actual)
	}
}

func TestCreate_RelativeStorage(t *testing.T) {
	fakeYtdlp(t)
	storage := newStorage(t)
	t.Chdir(filepath.Dir(storage))

	ds := NewDownloadService(filepath.Base(storage), nil)
	if err := ds.Create(context.Background(), radar.RadarItem{URL: "https://example.com"}); err != nil {
		t.Fatal(err)
	}
	expectFile(t, filepath.Join(storage, "files", "It's an Episode [abc].m4a"), "audio\n")
	expectFile(t, filepath.Join(storage, "images", "It's an Episode [abc].jpg"), "image\n")
}
