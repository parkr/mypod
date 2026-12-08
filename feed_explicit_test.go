package mypod

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/technoweenie/grohl"
)

func TestFeedExplicit(t *testing.T) {
	storage := t.TempDir()
	for file, content := range map[string]string{"files/ep.m4a": "audio", "images/ep.jpg": "image"} {
		file = filepath.Join(storage, file)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for explicit, expected := range map[bool]string{true: "yes", false: "no"} {
		h := NewFeedHandler(storage, grohl.CurrentContext).(*FeedHandler)
		items, err := h.ReadPodcastEpisodes(Config{Explicit: explicit})
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 || items[0].Explicit != expected {
			t.Fatalf("expected one episode with explicit=%s, got: %+v", expected, items)
		}
	}
}
