package main

import (
	"testing"

	"github.com/getsentry/sentry-go"
)

func TestScrubSentryEvent(t *testing.T) {
	t.Run("nil event", func(t *testing.T) {
		if got := scrubSentryEvent(nil, nil); got != nil {
			t.Fatalf("expected nil, got %+v", got)
		}
	})

	t.Run("event without request", func(t *testing.T) {
		ev := &sentry.Event{Message: "boom"}
		got := scrubSentryEvent(ev, nil)
		if got != ev || got.Message != "boom" {
			t.Fatalf("unexpected event: %+v", got)
		}
	})

	t.Run("clears sensitive request fields", func(t *testing.T) {
		ev := &sentry.Event{
			Request: &sentry.Request{
				URL:         "https://api.example.com/auth/otp/verify?phone=09123456789",
				Method:      "POST",
				Data:        `{"phone":"09123456789","code":"123456"}`,
				QueryString: "phone=09123456789&otp=123456",
				Cookies:     "session=secret-cookie",
			},
		}

		got := scrubSentryEvent(ev, nil)
		if got == nil || got.Request == nil {
			t.Fatalf("expected non-nil event and request")
		}
		if got.Request.Data != "" {
			t.Errorf("expected Request.Data to be empty, got %q", got.Request.Data)
		}
		if got.Request.QueryString != "" {
			t.Errorf("expected Request.QueryString to be empty, got %q", got.Request.QueryString)
		}
		if got.Request.Cookies != "" {
			t.Errorf("expected Request.Cookies to be empty, got %q", got.Request.Cookies)
		}
		if got.Request.Method != "POST" {
			t.Errorf("expected Request.Method to be preserved, got %q", got.Request.Method)
		}
	})
}
