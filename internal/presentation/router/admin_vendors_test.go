package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/memory"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/token"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/handler"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/router"
	"github.com/tahedig/too-good-to-go/backend/pkg/logger"
)

const (
	pendingStore  = "00000000-0000-4000-8000-000000000001"
	approvedStore = "00000000-0000-4000-8000-000000000002"
	adminOrigin   = "http://localhost:5173"
	rejectBody    = `{"reason_code":"unverifiable_address","message":"نشانی تحویل قابل تأیید نبود. لطفاً نشانی را اصلاح کنید."}`
	suspendBody   = `{"reason_code":"missed_pickups","message":"سه سفارش در هفته‌ی گذشته تحویل داده نشد."}`
)

type adminEnv struct {
	r       *gin.Engine
	stores  *memory.VendorApprovalRepository
	users   *memory.UserRepository
	adminID string
	tokens  map[string]string // role -> access token
}

func newAdminEnv(t *testing.T) *adminEnv {
	t.Helper()
	log := logger.New("debug", &bytes.Buffer{})
	users := memory.NewUserRepository()
	sessions := service.NewSessionService(users, token.NewJWTManager(rbacSecret, rbacIssuer, time.Hour),
		map[string]enum.Role{rbacVendorPhone: enum.RoleVendor, rbacAdminPhone: enum.RoleAdmin}, log)
	stores := memory.NewVendorApprovalRepository()
	at := time.Date(2026, 10, 19, 7, 10, 0, 0, time.UTC)
	stores.Add(model.VendorStore{ID: pendingStore, StoreName: "نانوایی سنتی", OwnerName: "سمیرا محمدی",
		Category: "نانوایی", Address: "خیابان شریعتی، پلاک ۲۴", Phone: "+989121111111",
		Description: "نان و شیرینی پایان روز", SubmittedAt: at, Status: enum.StoreStatusPending})
	stores.Add(model.VendorStore{ID: approvedStore, StoreName: "کافه رز", SubmittedAt: at.Add(-time.Hour),
		Status: enum.StoreStatusApproved})

	r, err := router.New(&bootstrap.Config{CORSAllowedOrigins: []string{adminOrigin}}, log, middleware.NewErrorHandler(log),
		middleware.NewAuthMiddleware(sessions), nil, router.Handlers{
			Health:         handler.NewHealthHandler(service.NewHealthService("test", time.Second, log)),
			Auth:           handler.NewAuthHandler(nil, nil),
			VendorApproval: handler.NewVendorApprovalHandler(service.NewVendorApprovalService(stores, log)),
		})
	if err != nil {
		t.Fatal(err)
	}
	e := &adminEnv{r: r, stores: stores, users: users, tokens: map[string]string{}}
	for role, phone := range map[string]string{"customer": rbacCustomerPhone, "vendor": rbacVendorPhone, "admin": rbacAdminPhone} {
		res, err := sessions.Login(context.Background(), phone)
		if err != nil {
			t.Fatal(err)
		}
		e.tokens[role] = res.AccessToken
		if role == "admin" {
			e.adminID = res.User.ID
		}
	}
	return e
}

func (e *adminEnv) call(method, path, role, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if role != "" {
		req.Header.Set("Authorization", "Bearer "+e.tokens[role])
	}
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	return w
}

func TestAdminVendorsRequireAdmin(t *testing.T) {
	e := newAdminEnv(t)
	routes := []struct{ method, path, body string }{
		{http.MethodGet, "/admin/vendors", ""},
		{http.MethodGet, "/admin/vendors/" + pendingStore, ""},
		{http.MethodPost, "/admin/vendors/" + pendingStore + "/approve", ""},
		{http.MethodPost, "/admin/vendors/" + pendingStore + "/reject", rejectBody},
		{http.MethodPost, "/admin/vendors/" + approvedStore + "/suspend", suspendBody},
		{http.MethodPost, "/admin/vendors/" + approvedStore + "/reactivate", ""},
	}
	e.tokens["invalid"] = "invalid-token"
	for _, caller := range []struct {
		role, code string
		status     int
	}{
		{"", exception.CodeUnauthorized, http.StatusUnauthorized},
		{"invalid", exception.CodeUnauthorized, http.StatusUnauthorized},
		{"customer", exception.CodeForbidden, http.StatusForbidden},
		{"vendor", exception.CodeForbidden, http.StatusForbidden},
	} {
		for _, rt := range routes {
			w := e.call(rt.method, rt.path, caller.role, rt.body)
			if w.Code != caller.status || decodeError(t, w).Code != caller.code {
				t.Errorf("%s %s as %q: got %d %s, want %d %s", rt.method, rt.path, caller.role, w.Code, w.Body, caller.status, caller.code)
			}
		}
	}

	// A signed admin token must lose write access when the stored role changes.
	e.users.SetAccess(e.adminID, enum.RoleCustomer, model.UserStatusActive)
	for _, rt := range routes {
		w := e.call(rt.method, rt.path, "admin", rt.body)
		if w.Code != http.StatusForbidden || decodeError(t, w).Code != exception.CodeForbidden {
			t.Errorf("%s %s with a demoted admin token: got %d %s", rt.method, rt.path, w.Code, w.Body)
		}
	}
	if history := e.stores.History(); len(history) != 0 {
		t.Fatalf("unauthorized requests wrote decision history: %+v", history)
	}
	for id, status := range map[string]enum.StoreStatus{pendingStore: enum.StoreStatusPending, approvedStore: enum.StoreStatusApproved} {
		store, err := e.stores.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if store.Status != status || store.Decision != nil || store.StatusUpdatedAt != nil {
			t.Errorf("unauthorized requests changed store %s: %+v", id, store)
		}
	}
}

func TestAdminListAndGetVendor(t *testing.T) {
	e := newAdminEnv(t)
	w := e.call(http.MethodGet, "/admin/vendors?status=pending,approved&page_size=1", "admin", "")
	var list dto.VendorListResponse
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &list) != nil {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	if list.Total != 2 || list.Page != 1 || list.PageSize != 1 || len(list.Items) != 1 || list.Items[0].ID != pendingStore ||
		list.Counts != (dto.VendorCountsResponse{Pending: 1, Approved: 1}) {
		t.Fatalf("list: %+v", list)
	}
	for _, field := range []string{`"email":null`, `"decision":null`, `"status_updated_at":null`, `"submitted_at":"2026-10-19T07:10:00Z"`} {
		if !strings.Contains(w.Body.String(), field) {
			t.Errorf("list body misses %s: %s", field, w.Body.String())
		}
	}

	if w := e.call(http.MethodGet, "/admin/vendors/"+pendingStore, "admin", ""); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), `"owner_name":"سمیرا محمدی"`) {
		t.Fatalf("get: %d %s", w.Code, w.Body.String())
	}
	w = e.call(http.MethodGet, "/admin/vendors/00000000-0000-4000-8000-000000000099", "admin", "")
	if w.Code != http.StatusNotFound || decodeError(t, w).Message != "فروشگاه پیدا نشد." {
		t.Fatalf("missing store: %d %s", w.Code, w.Body.String())
	}
	if w := e.call(http.MethodGet, "/admin/vendors?page_size=500", "admin", ""); w.Code != http.StatusBadRequest {
		t.Fatalf("bad page_size: %d", w.Code)
	}
}

func TestAdminDecisionsOverHTTP(t *testing.T) {
	const rejectionMessage = "نشانی تحویل قابل تأیید نبود. لطفاً نشانی را اصلاح کنید."
	const suspensionMessage = "سه سفارش در هفته‌ی گذشته تحویل داده نشد."
	cases := []struct {
		id, body, decisionType, reason, message string
		action, conflictAction                  enum.StoreAction
		from, to                                enum.StoreStatus
	}{
		{
			id: pendingStore, action: enum.StoreActionApprove, conflictAction: enum.StoreActionApprove,
			from: enum.StoreStatusPending, to: enum.StoreStatusApproved,
		},
		{
			id: pendingStore, action: enum.StoreActionReject, conflictAction: enum.StoreActionApprove,
			from: enum.StoreStatusPending, to: enum.StoreStatusRejected,
			body:         `{"reason_code":" unverifiable_address ","message":"  ` + rejectionMessage + `  ","status":"approved","decided_by":"someone else"}`,
			decisionType: "rejection", reason: "unverifiable_address", message: rejectionMessage,
		},
		{
			id: approvedStore, action: enum.StoreActionSuspend, conflictAction: enum.StoreActionSuspend,
			from: enum.StoreStatusApproved, to: enum.StoreStatusSuspended,
			body: suspendBody, decisionType: "suspension", reason: "missed_pickups", message: suspensionMessage,
		},
	}

	for _, tc := range cases {
		t.Run(string(tc.action), func(t *testing.T) {
			e := newAdminEnv(t)
			path := "/admin/vendors/" + tc.id
			changed := decodeVendorDecisionResponse(t, e.call(http.MethodPost, path+"/"+string(tc.action), "admin", tc.body))
			if changed.ID != tc.id || changed.Status != string(tc.to) || changed.StatusUpdatedAt == nil ||
				changed.StatusUpdatedAt.IsZero() {
				t.Fatalf("unexpected store state after %s: %+v", tc.action, changed)
			}
			if tc.decisionType == "" {
				if changed.Decision != nil {
					t.Fatalf("approval returned a reason: %+v", changed.Decision)
				}
			} else {
				d := changed.Decision
				if d == nil || d.Type != tc.decisionType || d.ReasonCode != tc.reason || d.Message != tc.message ||
					d.DecidedBy == "" || d.DecidedBy == "someone else" || !d.DecidedAt.Equal(*changed.StatusUpdatedAt) {
					t.Fatalf("unexpected recorded decision: %+v", d)
				}
			}

			// A conflicting action must preserve the state returned by a later GET.
			w := e.call(http.MethodPost, path+"/"+string(tc.conflictAction), "admin", tc.body)
			if w.Code != http.StatusConflict || decodeError(t, w).Code != exception.CodeConflict {
				t.Fatalf("conflicting action: %d %s", w.Code, w.Body)
			}
			if tc.to == enum.StoreStatusRejected && !strings.Contains(decodeError(t, w).Message, "در انتظار بررسی") {
				t.Fatalf("approve rejected store: %d %s", w.Code, w.Body)
			}
			readBack := decodeVendorDecisionResponse(t, e.call(http.MethodGet, path, "admin", ""))
			if !reflect.DeepEqual(readBack, changed) {
				t.Fatalf("GET returned %+v, want saved result %+v", readBack, changed)
			}
			want := model.StoreTransition{
				StoreID: tc.id, Action: tc.action, From: tc.from, To: tc.to,
				ReasonCode: tc.reason, Message: tc.message, AdminUserID: e.adminID,
			}
			if history := e.stores.History(); len(history) != 1 || history[0] != want {
				t.Fatalf("history = %+v, want exactly %+v", history, want)
			}
		})
	}
}

func TestAdminDecisionReasonsOverHTTP(t *testing.T) {
	const longEnough = "This reason explains the decision."
	for _, route := range []struct {
		action, id, validReason, wrongReason string
		status                               enum.StoreStatus
	}{
		{"reject", pendingStore, "unverifiable_address", "missed_pickups", enum.StoreStatusPending},
		{"suspend", approvedStore, "missed_pickups", "unverifiable_address", enum.StoreStatusApproved},
	} {
		t.Run(route.action, func(t *testing.T) {
			e := newAdminEnv(t)
			path := "/admin/vendors/" + route.id
			cases := []struct {
				name, body string
				wantFields []string
			}{
				{"missing fields", `{}`, []string{"reason_code", "message"}},
				{"wrong reason for action", `{"reason_code":"` + route.wrongReason + `","message":"` + longEnough + `"}`, []string{"reason_code"}},
				{"too short after trimming", `{"reason_code":"` + route.validReason + `","message":"  ` + strings.Repeat("آ", 19) + `  "}`, []string{"message"}},
				{"too long", `{"reason_code":"` + route.validReason + `","message":"` + strings.Repeat("آ", 501) + `"}`, []string{"message"}},
				{"malformed JSON", `not json`, nil},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					w := e.call(http.MethodPost, path+"/"+route.action, "admin", tc.body)
					if w.Code != http.StatusBadRequest || decodeError(t, w).Code != exception.CodeBadRequest {
						t.Fatalf("invalid decision: %d %s", w.Code, w.Body)
					}
					var response struct {
						Error struct {
							Details []exception.FieldError `json:"details"`
						} `json:"error"`
					}
					if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
						t.Fatal(err)
					}
					fields := make([]string, 0, len(response.Error.Details))
					for _, detail := range response.Error.Details {
						fields = append(fields, detail.Field)
					}
					slices.Sort(fields)
					want := slices.Clone(tc.wantFields)
					slices.Sort(want)
					if !slices.Equal(fields, want) {
						t.Errorf("error fields = %v, want %v", fields, want)
					}
				})
			}

			store := decodeVendorDecisionResponse(t, e.call(http.MethodGet, path, "admin", ""))
			if store.Status != string(route.status) || store.StatusUpdatedAt != nil || store.Decision != nil {
				t.Fatalf("invalid requests changed the store: %+v", store)
			}
			if history := e.stores.History(); len(history) != 0 {
				t.Fatalf("invalid requests wrote decision history: %+v", history)
			}
		})
	}
}

func TestAdminReactivateClearsSuspensionReason(t *testing.T) {
	e := newAdminEnv(t)
	path := "/admin/vendors/" + approvedStore
	decodeVendorDecisionResponse(t, e.call(http.MethodPost, path+"/suspend", "admin", suspendBody))
	reactivated := decodeVendorDecisionResponse(t, e.call(http.MethodPost, path+"/reactivate", "admin", ""))
	if reactivated.Status != string(enum.StoreStatusApproved) || reactivated.Decision != nil {
		t.Fatalf("reactivation response: %+v", reactivated)
	}
	store := decodeVendorDecisionResponse(t, e.call(http.MethodGet, path, "admin", ""))
	if store.Status != string(enum.StoreStatusApproved) || store.Decision != nil {
		t.Fatalf("reactivated store: %+v", store)
	}
}

func decodeVendorDecisionResponse(t *testing.T, w *httptest.ResponseRecorder) dto.VendorResponse {
	t.Helper()
	var response dto.VendorResponse
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil {
		t.Fatalf("store response: %d %s", w.Code, w.Body)
	}
	return response
}

func TestCORSForAdminPanel(t *testing.T) {
	e := newAdminEnv(t)

	req := httptest.NewRequest(http.MethodOptions, "/admin/vendors/"+pendingStore+"/approve", nil)
	req.Header.Set("Origin", adminOrigin)
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization")
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != adminOrigin ||
		!strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Authorization") ||
		!strings.Contains(w.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Fatalf("preflight: %d %v", w.Code, w.Header())
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/vendors", nil)
	req.Header.Set("Origin", adminOrigin)
	req.Header.Set("Authorization", "Bearer "+e.tokens["admin"])
	w = httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != adminOrigin {
		t.Fatalf("actual request: %d %v", w.Code, w.Header())
	}

	req = httptest.NewRequest(http.MethodOptions, "/admin/vendors", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Access-Control-Request-Method", "GET")
	w = httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("unknown origin must get no CORS headers: %v", w.Header())
	}
}
