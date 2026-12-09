package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/parkr/radar"
)

// fakeStorage records the URLs it is asked to download.
type fakeStorage chan string

func (s fakeStorage) Create(ctx context.Context, m radar.RadarItem) error {
	s <- m.URL
	return nil
}

func (s fakeStorage) Shutdown(ctx context.Context) {}

func postEmail(h http.Handler, form url.Values) int {
	req := httptest.NewRequest("POST", "/emails", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code
}

// expectDownloads emails each URL in turn and waits for it to be downloaded.
func expectDownloads(t *testing.T, mg radar.MailgunService, urls ...string) {
	t.Helper()
	storage := make(fakeStorage, len(urls))
	h := newEmailHandler(storage, mg, []string{"me@example.com"}, false, "")
	go h.Start()
	for _, u := range urls {
		code := postEmail(h, url.Values{"From": {"me@example.com"}, "body-plain": {u}})
		if code != http.StatusCreated {
			t.Fatalf("emailing %s: expected status 201, got %d", u, code)
		}
		select {
		case actual := <-storage:
			if actual != u {
				t.Fatalf("expected %s to be downloaded, got %s", u, actual)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s was never downloaded", u)
		}
	}
}

func TestEmailHandler_KeepsDownloading(t *testing.T) {
	expectDownloads(t, radar.NewMailgunService(nil, ""),
		"https://example.com/1", "https://example.com/2", "https://example.com/3")
}

func TestReadAdditionalYtdlArgs(t *testing.T) {
	storage := "testdata/storage"
	actual := readAdditionalYtdlArgs(storage)
	expected := []string{"--foo", "--bar", "--baz"}
	if len(actual) != len(expected) {
		t.Fatalf("expected %v, got %v", expected, actual)
	}
}

func TestReadAdditionalYtdlArgs_NonStringCausesFailure(t *testing.T) {
	storage := "testdata/storage-bad-yt-dlp-args"
	actual := readAdditionalYtdlArgs(storage)
	expected := []string{}
	if len(actual) != len(expected) {
		t.Fatalf("expected %v, got %v", expected, actual)
	}
}

func TestGetMailgunService_MissingCredentials(t *testing.T) {
	t.Setenv("MG_FROM_EMAIL", "mypod@example.com")
	t.Setenv("MG_API_KEY", "")
	t.Setenv("MG_DOMAIN", "")
	// The reply to the first URL is sent before the second is downloaded.
	expectDownloads(t, getMailgunService(), "https://example.com/1", "https://example.com/2")
}

func TestEmailHandler_WebhookSigningKey(t *testing.T) {
	h := newEmailHandler(make(fakeStorage, 1), radar.NewMailgunService(nil, ""), []string{"me@example.com"}, false, "key")
	// radar checks the signature itself; this only checks mypod passes the key on.
	code := postEmail(h, url.Values{"From": {"me@example.com"}, "body-plain": {"https://example.com/1"}})
	if code != http.StatusUnauthorized {
		t.Fatalf("expected an unsigned email to get status 401, got %d", code)
	}
}
