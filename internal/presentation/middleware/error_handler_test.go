package middleware_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	sentrygin "github.com/getsentry/sentry-go/gin"
	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	"github.com/tahedig/too-good-to-go/backend/pkg/logger"
)

func TestErrorHandlerSentryCapture(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)

	var (
		mu     sync.Mutex
		events []*sentry.Event
	)
	if err := sentry.Init(sentry.ClientOptions{
		Dsn: "https://public@example.com/1",
		BeforeSend: func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			mu.Lock()
			events = append(events, event)
			mu.Unlock()
			return nil // drop event after capturing so no network call is made
		},
	}); err != nil {
		t.Fatalf("sentry.Init failed: %v", err)
	}
	defer sentry.Flush(time.Second)

	var logs bytes.Buffer
	log := logger.New("debug", &logs)
	errHandler := middleware.NewErrorHandler(log)

	r := gin.New()
	r.Use(
		middleware.RequestID(),
		errHandler.Recover(),
		sentrygin.New(sentrygin.Options{Repanic: true}),
		errHandler.Handle(),
	)

	r.GET("/client-error", func(c *gin.Context) {
		_ = c.Error(exception.NewConflict("already exists"))
	})
	r.GET("/server-error", func(c *gin.Context) {
		c.Set(bootstrap.CtxKeyUserID, "user-123")
		c.Set(bootstrap.CtxKeyUserRole, "customer")
		_ = c.Error(errors.New("database connection lost"))
	})
	r.GET("/panic", func(c *gin.Context) {
		c.Set(bootstrap.CtxKeyUserID, "user-456")
		c.Set(bootstrap.CtxKeyUserRole, "vendor")
		panic("unexpected nil pointer")
	})

	getEvents := func() []*sentry.Event {
		mu.Lock()
		defer mu.Unlock()
		out := make([]*sentry.Event, len(events))
		copy(out, events)
		return out
	}

	// 4xx errors must NOT be reported to Sentry.
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/client-error", nil))
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", w.Code)
	}
	if got := getEvents(); len(got) != 0 {
		t.Fatalf("expected 0 Sentry events for 4xx, got %d", len(got))
	}

	// 5xx errors MUST be reported to Sentry with request_id and user context.
	w = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/server-error", nil)
	req.Header.Set(bootstrap.HeaderRequestID, "req-abc-123")
	r.ServeHTTP(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	got := getEvents()
	if len(got) != 1 {
		t.Fatalf("expected 1 Sentry event for 5xx, got %d", len(got))
	}
	if got[0].Tags["request_id"] != "req-abc-123" {
		t.Errorf("expected request_id tag req-abc-123, got %q", got[0].Tags["request_id"])
	}
	if got[0].User.ID != "user-123" {
		t.Errorf("expected user ID user-123, got %q", got[0].User.ID)
	}

	// Panics MUST be captured once by sentrygin with request/user tags and still return 500 via Recover().
	w = httptest.NewRecorder()
	panicReq := httptest.NewRequest(http.MethodGet, "/panic", nil)
	panicReq.Header.Set(bootstrap.HeaderRequestID, "req-panic-123")
	r.ServeHTTP(w, panicReq)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 for panic, got %d", w.Code)
	}
	got = getEvents()
	if len(got) != 2 {
		t.Fatalf("expected 2 total Sentry events (1 for 5xx, 1 for panic), got %d", len(got))
	}
	panicEvent := got[1]
	if panicEvent.Tags["request_id"] != "req-panic-123" {
		t.Errorf("expected panic request_id tag req-panic-123, got %q", panicEvent.Tags["request_id"])
	}
	if panicEvent.Tags["user_id"] != "user-456" {
		t.Errorf("expected panic user_id tag user-456, got %q", panicEvent.Tags["user_id"])
	}
	if panicEvent.Tags["user_role"] != "vendor" {
		t.Errorf("expected panic user_role tag vendor, got %q", panicEvent.Tags["user_role"])
	}
	if panicEvent.User.ID != "user-456" {
		t.Errorf("expected panic user ID user-456, got %q", panicEvent.User.ID)
	}
}
