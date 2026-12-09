package mypod

import (
	"encoding/json"
	"encoding/xml"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jbub/podcasts"
	"github.com/technoweenie/grohl"
)

func TestEpisodeThumbnailPath(t *testing.T) {
	testcases := []struct {
		thumbnails  []string
		episodePath string
		expected    string
	}{
		{
			thumbnails:  []string{},
			episodePath: "A Very Complicated Episode (Name).m4a",
			expected:    "",
		},
		{
			thumbnails:  []string{"A Very Complicated Episode (Name).webp"},
			episodePath: "A Very Complicated Episode (Name).m4a",
			expected:    "/images/A Very Complicated Episode (Name).webp",
		},
		{
			thumbnails:  []string{"A Very, Very Complicated Episode (Name).jpg", "A Very Complicated Episode (Name).webp"},
			episodePath: "A Very Complicated Episode (Name).m4a",
			expected:    "/images/A Very Complicated Episode (Name).webp",
		},
		{
			thumbnails:  []string{"A Very, Very Complicated Episode (Name).jpg", "A Very Complicated Episode (Name).webp"},
			episodePath: "A Very Complicated Episode (Name)-bmSAYlu0NcY.m4a",
			expected:    "/images/A Very Complicated Episode (Name).webp",
		},
		{
			thumbnails:  []string{"A Very - indeed very - Very Complicated Episode (Name).jpg", "A Very - indeed very - Complicated Episode (Name).webp"},
			episodePath: "A Very - indeed very - Complicated Episode (Name)-bmSAYlu0NcY.m4a",
			expected:    "/images/A Very - indeed very - Complicated Episode (Name).webp",
		},
		{
			// Another episode of the same show isn't a match.
			thumbnails:  []string{"My Show - Ep 1 [bmSAYlu0NcY].jpg", "My Show - Ep 50.jpg"},
			episodePath: "My Show - Ep 5 [dQw4w9WgXcQ].m4a",
			expected:    "",
		},
		{
			thumbnails:  []string{"My Show - Ep 50.jpg"},
			episodePath: "My Show - Ep 5.m4a",
			expected:    "",
		},
		{
			// Nor is the same title with a different video ID.
			thumbnails:  []string{"My Show [bmSAYlu0NcY].jpg"},
			episodePath: "My Show [dQw4w9WgXcQ].m4a",
			expected:    "",
		},
		{
			thumbnails:  []string{"My Show [dQw4w9WgXcQ].description", "My Show.jpg", "My Show [dQw4w9WgXcQ].webp"},
			episodePath: "My Show [dQw4w9WgXcQ].m4a",
			expected:    "/images/My Show [dQw4w9WgXcQ].webp",
		},
		{
			thumbnails:  []string{"My Show [dQw4w9WgXcQ].webp"},
			episodePath: "My Show.m4a",
			expected:    "/images/My Show [dQw4w9WgXcQ].webp",
		},
	}
	for _, testcase := range testcases {
		actual := episodeThumbnailPath(testcase.thumbnails, testcase.episodePath)
		if actual != testcase.expected {
			t.Fatalf("fetched incorrect thumbnail path: expected %q, got: %q", testcase.expected, actual)
		}
	}
}

func TestParseDuration(t *testing.T) {
	testcases := map[string]string{
		"27.193469\n":   "0:27",
		"754.000000\n":  "12:34",
		"3723.500000\n": "1:02:03",
	}
	for output, expected := range testcases {
		duration, err := parseDuration(output)
		if err != nil {
			t.Fatalf("unable to parse %q: %v", output, err)
		}
		// Check what ends up in the feed, not just the parsed value.
		actual, err := xml.Marshal(podcasts.NewDuration(duration))
		if err != nil {
			t.Fatal(err)
		}
		if want := "<Duration>" + expected + "</Duration>"; string(actual) != want {
			t.Fatalf("incorrect duration for %q: expected %s, got: %s", output, want, actual)
		}
	}

	if _, err := parseDuration("N/A\n"); err == nil {
		t.Fatal("expected an error when ffprobe doesn't know the duration")
	}
}

// getFeed returns the feed for a podcast with the given config and files.
func getFeed(t *testing.T, conf Config, files ...string) string {
	t.Helper()
	storage := t.TempDir()
	configJSON, err := json.Marshal(conf)
	if err != nil {
		t.Fatal(err)
	}
	contents := map[string][]byte{"podcast.json": configJSON}
	for _, file := range files {
		contents[file] = []byte("content")
	}
	for file, content := range contents {
		file = filepath.Join(storage, file)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	w := httptest.NewRecorder()
	NewFeedHandler(storage, grohl.CurrentContext).ServeHTTP(w, httptest.NewRequest("GET", "/feed.xml", nil))
	if w.Code != 200 {
		t.Fatalf("expected status 200, got %d: %s", w.Code, w.Body)
	}
	return w.Body.String()
}

func TestFeedURLs(t *testing.T) {
	for _, baseURL := range []string{"https://example.com", "https://example.com/mypod"} {
		feed := getFeed(t, Config{BaseURL: baseURL, Image: "/podcast.jpg"},
			"files/100% real?.m4a", "files/show/ep.m4a", "images/ep.jpg")
		for _, expected := range []string{
			`<enclosure url="` + baseURL + `/files/100%25%20real%3F.m4a"`,
			`<enclosure url="` + baseURL + `/files/show/ep.m4a"`,
			`<itunes:image href="` + baseURL + `/images/ep.jpg"`,
			`<itunes:image href="` + baseURL + `/podcast.jpg"`,
		} {
			if !strings.Contains(feed, expected) {
				t.Errorf("expected the feed to contain %s, got: %s", expected, feed)
			}
		}
	}
}
