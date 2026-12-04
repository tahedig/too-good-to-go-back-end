package sms

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFerzzSenderSendsOTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/send" ||
			r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected Ferzz request: %s %s", r.Method, r.URL.Path)
		}
		body, err := io.ReadAll(r.Body)
		want := `{"token":"test-token","destination":"989123456789","action":"sms","payload":{"code":"012345"}}`
		if err != nil || string(body) != want {
			t.Errorf("unexpected Ferzz body %s, error %v", body, err)
		}
		fmt.Fprint(w, `{"status":200,"track_id":"test"}`)
	}))
	defer server.Close()

	sender := NewFerzzSender("test-token")
	sender.endpoint = server.URL + "/send"
	if err := sender.SendOTP(t.Context(), "+989123456789", "012345", time.Minute); err != nil {
		t.Fatal(err)
	}
}

func TestFerzzSenderRejectsFailedRequests(t *testing.T) {
	cases := []struct {
		name       string
		httpStatus int
		body       string
	}{
		{name: "HTTP error", httpStatus: 429, body: `{"status":429}`},
		{name: "API error", httpStatus: 200, body: `{"status":400}`},
		{name: "invalid response", httpStatus: 200, body: "test-token 012345"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.httpStatus)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()

			sender := NewFerzzSender("test-token")
			sender.endpoint = server.URL
			err := sender.SendOTP(t.Context(), "+989123456789", "012345", time.Minute)
			if err == nil {
				t.Fatal("expected Ferzz send failure")
			}
			if strings.Contains(err.Error(), "test-token") || strings.Contains(err.Error(), "012345") {
				t.Fatal("error exposed request credentials or OTP")
			}
		})
	}
}
