package router_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/geocoding"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/memory"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/sms"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/token"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/router"
)

func newLocationTestRouter(t *testing.T, rateLimit int) (http.Handler, string) {
	t.Helper()
	log := slog.New(slog.DiscardHandler)
	users := memory.NewUserRepository()
	tokens := token.NewJWTManager("test-secret-with-at-least-32-characters!!", "tgtg-test", time.Hour)
	limiter := memory.NewRateLimiter()

	customer, err := users.FindOrCreateByPhone(t.Context(), &model.User{
		ID:     "cust-loc-test",
		Phone:  "+989121112233",
		Role:   enum.RoleCustomer,
		Status: model.UserStatusActive,
	})
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}
	accessToken, _, err := tokens.Issue(customer)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	authSvc := service.NewAuthService(memory.NewOTPRepository(), sms.NewFakeSender(log, true), service.OTPConfig{
		Length: 6, TTL: time.Minute, MaxAttempts: 5, ResendCooldown: time.Minute,
	}, log)
	sessionSvc := service.NewSessionService(users, tokens, nil, log)
	locSvc := service.NewLocationService(geocoding.NewLocalProvider())
	profSvc := service.NewProfileService(users)

	cfg := &bootstrap.Config{
		LocationRateLimit:  rateLimit,
		LocationRateWindow: time.Minute,
	}
	r, err := router.New(
		cfg,
		log,
		middleware.NewErrorHandler(log),
		middleware.NewAuthMiddleware(sessionSvc),
		limiter,
		router.Handlers{
			Health:   handler.NewHealthHandler(service.NewHealthService("test", time.Second, log)),
			Auth:     handler.NewAuthHandler(authSvc, sessionSvc),
			Location: handler.NewLocationHandler(locSvc),
			Profile:  handler.NewProfileHandler(profSvc),
		},
	)
	if err != nil {
		t.Fatalf("router.New: %v", err)
	}
	return r, accessToken
}

func TestLocationsReverseGeocodeAndSearchUnauthenticated(t *testing.T) {
	r, accessToken := newLocationTestRouter(t, 20)

	// 1. Reverse geocode without auth.
	req := httptest.NewRequest(http.MethodGet, "/locations/reverse-geocode?lat=35.7219&lng=51.3347", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var rev dto.ReverseGeocodeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &rev); err != nil {
		t.Fatalf("unmarshal reverse response: %v", err)
	}
	if rev.LocationName != "تهران، ولیعصر" || rev.City != "تهران" || rev.District != "ولیعصر" {
		t.Fatalf("unexpected reverse response: %+v", rev)
	}
	if rev.Latitude != 35.7219 || rev.Longitude != 51.3347 {
		t.Fatalf("unexpected coordinates: %+v", rev)
	}

	// 2. Manual search without auth.
	searchReq := httptest.NewRequest(http.MethodGet, "/locations/search?q=ولیعصر&limit=5", nil)
	searchRec := httptest.NewRecorder()
	r.ServeHTTP(searchRec, searchReq)

	if searchRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", searchRec.Code, searchRec.Body.String())
	}
	var searchResp dto.LocationSearchResponse
	if err := json.Unmarshal(searchRec.Body.Bytes(), &searchResp); err != nil {
		t.Fatalf("unmarshal search response: %v", err)
	}
	if len(searchResp.Items) == 0 || searchResp.Items[0].LocationName != "تهران، ولیعصر" {
		t.Fatalf("unexpected search response: %+v", searchResp)
	}

	// 3. Save selected location using existing PUT /customer/location.
	savePayload, _ := json.Marshal(dto.UpdateCustomerLocationRequest{
		LocationName: searchResp.Items[0].LocationName,
		Latitude:     &searchResp.Items[0].Latitude,
		Longitude:    &searchResp.Items[0].Longitude,
	})
	putReq := httptest.NewRequest(http.MethodPut, "/customer/location", bytes.NewReader(savePayload))
	putReq.Header.Set("Authorization", "Bearer "+accessToken)
	putReq.Header.Set("Content-Type", "application/json")
	putRec := httptest.NewRecorder()
	r.ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from PUT /customer/location, got %d: %s", putRec.Code, putRec.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/customer/location", nil)
	getReq.Header.Set("Authorization", "Bearer "+accessToken)
	getRec := httptest.NewRecorder()
	r.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("expected 200 from GET /customer/location, got %d: %s", getRec.Code, getRec.Body.String())
	}
	var saved dto.CustomerLocationResponse
	if err := json.Unmarshal(getRec.Body.Bytes(), &saved); err != nil {
		t.Fatalf("unmarshal saved location: %v", err)
	}
	if saved.LocationName != "تهران، ولیعصر" || saved.Latitude == nil || *saved.Latitude != 35.7219 {
		t.Fatalf("unexpected saved customer location: %+v", saved)
	}
}

func TestLocationsValidationErrors(t *testing.T) {
	r, _ := newLocationTestRouter(t, 20)

	cases := []string{
		"/locations/reverse-geocode",
		"/locations/reverse-geocode?lat=35.7",
		"/locations/reverse-geocode?lat=abc&lng=51.3",
		"/locations/reverse-geocode?lat=95&lng=51.3",
		"/locations/reverse-geocode?lat=35.7&lng=181",
		"/locations/search",
		"/locations/search?q=",
		"/locations/search?q=تهران&limit=0",
		"/locations/search?q=تهران&limit=abc",
	}

	for _, path := range cases {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: expected 400, got %d: %s", path, rec.Code, rec.Body.String())
		}
		var errResp dto.ErrorResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
			t.Fatalf("%s: unmarshal error response: %v", path, err)
		}
		if errResp.Error.Code != exception.CodeBadRequest || errResp.Error.RequestID == "" {
			t.Fatalf("%s: expected standard BAD_REQUEST error with request_id, got %+v", path, errResp)
		}
	}
}

func TestLocationsRateLimit(t *testing.T) {
	r, _ := newLocationTestRouter(t, 2)

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/locations/reverse-geocode?lat=35.7219&lng=51.3347", nil)
		req.RemoteAddr = "198.51.100.10:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i+1, rec.Code)
		}
	}

	blockedReq := httptest.NewRequest(http.MethodGet, "/locations/search?q=تهران", nil)
	blockedReq.RemoteAddr = "198.51.100.10:1234"
	blockedRec := httptest.NewRecorder()
	r.ServeHTTP(blockedRec, blockedReq)
	if blockedRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when rate limit exceeded, got %d: %s", blockedRec.Code, blockedRec.Body.String())
	}
	if blockedRec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
	var errResp dto.ErrorResponse
	if err := json.Unmarshal(blockedRec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("unmarshal 429 response: %v", err)
	}
	if errResp.Error.Code != exception.CodeTooManyRequests {
		t.Fatalf("expected TOO_MANY_REQUESTS, got %+v", errResp)
	}
}
