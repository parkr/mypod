package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/parkr/radar"
)

func signedEmail(key string, sentAt time.Time) url.Values {
	timestamp, token := strconv.FormatInt(sentAt.Unix(), 10), "token"
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(timestamp + token))
	return url.Values{
		"From":       {"me@example.com"},
		"body-plain": {"https://example.com/1"},
		"timestamp":  {timestamp},
		"token":      {token},
		"signature":  {hex.EncodeToString(mac.Sum(nil))},
	}
}

func TestVerifyMailgunSignature(t *testing.T) {
	unsigned := url.Values{"From": {"me@example.com"}, "body-plain": {"https://example.com/1"}}
	testcases := []struct {
		name     string
		key      string
		form     url.Values
		expected int
	}{
		{"signed", "key", signedEmail("key", time.Now()), http.StatusCreated},
		{"retried hours later", "key", signedEmail("key", time.Now().Add(-8*time.Hour)), http.StatusCreated},
		{"too old", "key", signedEmail("key", time.Now().Add(-13*time.Hour)), http.StatusUnauthorized},
		{"wrong key", "key", signedEmail("other", time.Now()), http.StatusUnauthorized},
		{"unsigned", "key", unsigned, http.StatusUnauthorized},
		{"no key configured", "", unsigned, http.StatusCreated},
	}
	for _, testcase := range testcases {
		t.Run(testcase.name, func(t *testing.T) {
			handler := newEmailHandler(make(fakeStorage, 1), radar.NewMailgunService(nil, ""), []string{"me@example.com"}, false)
			actual := postEmail(verifyMailgunSignature(testcase.key, handler), testcase.form)
			if actual != testcase.expected {
				t.Fatalf("expected status %d, got %d", testcase.expected, actual)
			}
		})
	}
}
