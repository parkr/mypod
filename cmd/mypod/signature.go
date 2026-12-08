package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/mailgun/mailgun-go/v4"
	"github.com/parkr/radar"
)

// maxSignatureAge limits how long a leaked signature can be reused. Mailgun
// retries a failed delivery for 8 hours, so it has to be longer than that.
const maxSignatureAge = 12 * time.Hour

// verifyMailgunSignature rejects requests that Mailgun didn't sign with
// signingKey. With no key, it lets everything through.
func verifyMailgunSignature(signingKey string, next http.Handler) http.Handler {
	if signingKey == "" {
		radar.Println("MG_WEBHOOK_SIGNING_KEY is not set: accepting emails without checking that they come from Mailgun")
		return next
	}

	mg := mailgun.NewMailgun("", "")
	mg.SetWebhookSigningKey(signingKey)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "cannot parse form", http.StatusBadRequest)
			return
		}
		timestamp := r.PostForm.Get("timestamp")
		verified, err := mg.VerifyWebhookSignature(mailgun.Signature{
			TimeStamp: timestamp,
			Token:     r.PostForm.Get("token"),
			Signature: r.PostForm.Get("signature"),
		})
		if err != nil || !verified || !isRecent(timestamp) {
			radar.Println("rejected an email without a valid Mailgun signature")
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isRecent(timestamp string) bool {
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	return err == nil && time.Since(time.Unix(seconds, 0)).Abs() < maxSignatureAge
}
