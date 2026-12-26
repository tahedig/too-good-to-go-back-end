package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/application/service"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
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
	"github.com/tahedig/too-good-to-go/backend/pkg/security"
)

type ordersEnv struct {
	r        *gin.Engine
	sessions serviceinterface.SessionService
	users    *memory.UserRepository
	orders   *memory.OrderRepository
}

func newOrdersEnv(t *testing.T) *ordersEnv {
	t.Helper()
	log := logger.New("debug", &bytes.Buffer{})
	users, orders := memory.NewUserRepository(), memory.NewOrderRepository()
	sessions := service.NewSessionService(users, token.NewJWTManager(rbacSecret, rbacIssuer, time.Hour),
		map[string]enum.Role{rbacVendorPhone: enum.RoleVendor}, log)
	r, err := router.New(&bootstrap.Config{}, log, middleware.NewErrorHandler(log), middleware.NewAuthMiddleware(sessions), nil,
		router.Handlers{
			Health: handler.NewHealthHandler(service.NewHealthService("test", time.Second, log)),
			Auth:   handler.NewAuthHandler(nil, nil),
			Order:  handler.NewOrderHandler(service.NewOrderService(orders)),
		})
	if err != nil {
		t.Fatal(err)
	}
	return &ordersEnv{r: r, sessions: sessions, users: users, orders: orders}
}

func (e *ordersEnv) login(t *testing.T, phone string) *serviceinterface.AuthResult {
	t.Helper()
	res, err := e.sessions.Login(context.Background(), phone)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (e *ordersEnv) list(t *testing.T, tok string, query url.Values) (*httptest.ResponseRecorder, dto.OrderListResponse) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/orders?"+query.Encode(), nil)
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	var body dto.OrderListResponse
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v: %s", err, w.Body.String())
		}
	}
	return w, body
}

func (e *ordersEnv) addOrder(t *testing.T, userID string, status enum.OrderStatus, createdAt time.Time) string {
	t.Helper()
	id, err := security.NewID()
	if err != nil {
		t.Fatal(err)
	}
	pickup := createdAt.Add(4 * time.Hour)
	end := pickup.Add(time.Hour)
	e.orders.Add(userID, model.Order{
		ID: id, Status: status, CreatedAt: createdAt, ReservedUntil: createdAt.Add(10 * time.Minute),
		Store:      model.OrderStore{ID: "550e8400-e29b-41d4-a716-446655440000", Name: "نان صبحگاهی", City: "تهران", AddressLine: "خیابان ولیعصر، پلاک ۱۲"},
		Items:      []model.OrderItem{{Title: "Bread surprise bag", OfferType: "surprise_bag", Quantity: 1, UnitPrice: 40000}},
		ItemsTotal: 40000, TotalAmount: 40000, PickupStart: &pickup, PickupEnd: &end,
	})
	return id
}

func TestOrdersRequireAuthentication(t *testing.T) {
	e := newOrdersEnv(t)
	customer := e.login(t, rbacCustomerPhone)
	orderID := e.addOrder(t, customer.User.ID, enum.OrderStatusPaid, time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC))
	expired, _, err := token.NewJWTManager(rbacSecret, rbacIssuer, -time.Hour).Issue(customer.User)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ name, token string }{
		{"missing token", ""},
		{"invalid token", "garbage"},
		{"expired token", expired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, _ := e.list(t, tc.token, nil)
			assertOrdersDenied(t, w, http.StatusUnauthorized, exception.CodeUnauthorized, orderID)
		})
	}

	// The same token has access until the account's stored permissions change.
	w, page := e.list(t, customer.AccessToken, nil)
	if w.Code != http.StatusOK || len(page.Orders) != 1 || page.Orders[0].ID != orderID {
		t.Fatalf("valid session: %d %s", w.Code, w.Body)
	}
	for _, tc := range []struct {
		name   string
		role   enum.Role
		status model.UserStatus
	}{
		{"suspended account", enum.RoleCustomer, model.UserStatusSuspended},
		{"role removed", "", model.UserStatusActive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.users.SetAccess(customer.User.ID, tc.role, tc.status)
			w, _ := e.list(t, customer.AccessToken, nil)
			assertOrdersDenied(t, w, http.StatusForbidden, exception.CodeForbidden, orderID)
		})
	}
}

func assertOrdersDenied(t *testing.T, w *httptest.ResponseRecorder, status int, code, orderID string) {
	t.Helper()
	if w.Code != status || decodeError(t, w).Code != code {
		t.Fatalf("orders access: got %d %s, want %d %s", w.Code, w.Body, status, code)
	}
	if strings.Contains(w.Body.String(), orderID) {
		t.Fatalf("error response included a private order: %s", w.Body)
	}
}

func TestOrdersResponseShape(t *testing.T) {
	e := newOrdersEnv(t)
	alice := e.login(t, rbacCustomerPhone)
	at := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	paid := e.addOrder(t, alice.User.ID, enum.OrderStatusPaid, at)
	pending := e.addOrder(t, alice.User.ID, enum.OrderStatusPendingPayment, at.Add(time.Minute))

	w, body := e.list(t, alice.AccessToken, nil)
	if w.Code != http.StatusOK || len(body.Orders) != 2 || body.NextCursor != nil {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Error("order history must not be cached")
	}
	p, o := body.Orders[0], body.Orders[1]
	if p.ID != pending || p.Group != "upcoming" || p.ReservedUntil == nil || p.PaymentStatus != nil {
		t.Fatalf("pending order: %+v", p)
	}
	if o.ID != paid || o.Status != "paid" || o.ReservedUntil != nil || o.Store.PickupAddress != "تهران، خیابان ولیعصر، پلاک ۱۲" ||
		len(o.Items) != 1 || o.Items[0].OfferType != "surprise_bag" || o.TotalAmount != 40000 || o.PickupStart == nil {
		t.Fatalf("paid order: %+v", o)
	}
}

func TestOrdersAreScopedToTheCaller(t *testing.T) {
	e := newOrdersEnv(t)
	alice := e.login(t, rbacCustomerPhone)
	bob := e.login(t, "+989125555555")
	vendor := e.login(t, rbacVendorPhone)
	at := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	aliceOrder := e.addOrder(t, alice.User.ID, enum.OrderStatusCompleted, at)
	bobOrder := e.addOrder(t, bob.User.ID, enum.OrderStatusCompleted, at)
	vendorOrder := e.addOrder(t, vendor.User.ID, enum.OrderStatusPaid, at)

	// Vendors may buy too, and see only their own purchases.
	for _, tc := range []struct{ name, token, orderID string }{
		{"first customer", alice.AccessToken, aliceOrder},
		{"second customer", bob.AccessToken, bobOrder},
		{"vendor as buyer", vendor.AccessToken, vendorOrder},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, body := e.list(t, tc.token, nil)
			if w.Code != http.StatusOK || len(body.Orders) != 1 || body.Orders[0].ID != tc.orderID || body.NextCursor != nil {
				t.Fatalf("wanted only order %s: %d %s", tc.orderID, w.Code, w.Body)
			}
		})
	}
}

func TestOrdersCursorKeepsCallerScope(t *testing.T) {
	e := newOrdersEnv(t)
	alice := e.login(t, rbacCustomerPhone)
	bob := e.login(t, "+989125555555")
	at := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	aliceFirst := e.addOrder(t, alice.User.ID, enum.OrderStatusCompleted, at.Add(3*time.Hour))
	e.addOrder(t, alice.User.ID, enum.OrderStatusCompleted, at)
	bobFirst := e.addOrder(t, bob.User.ID, enum.OrderStatusCompleted, at.Add(2*time.Hour))
	bobLast := e.addOrder(t, bob.User.ID, enum.OrderStatusCompleted, at.Add(time.Hour))

	w, page := e.list(t, alice.AccessToken, url.Values{"limit": {"1"}})
	if w.Code != http.StatusOK || page.NextCursor == nil || len(page.Orders) != 1 || page.Orders[0].ID != aliceFirst {
		t.Fatalf("first customer page: %d %s", w.Code, w.Body)
	}

	w, page = e.list(t, bob.AccessToken, url.Values{"cursor": {*page.NextCursor}, "group": {"past"}})
	if w.Code != http.StatusOK || len(page.Orders) != 2 || page.Orders[0].ID != bobFirst ||
		page.Orders[1].ID != bobLast || page.NextCursor != nil {
		t.Fatalf("cursor must return only the second customer's matching orders: %d %s", w.Code, w.Body)
	}
}

func TestOrdersEmptyHistory(t *testing.T) {
	e := newOrdersEnv(t)
	alice := e.login(t, rbacCustomerPhone)
	bob := e.login(t, "+989125555555")
	newCustomer := e.login(t, "+989125555556")
	at := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	e.addOrder(t, alice.User.ID, enum.OrderStatusCompleted, at)
	e.addOrder(t, bob.User.ID, enum.OrderStatusPaid, at)

	for _, tc := range []struct {
		name, token string
		query       url.Values
	}{
		{"no purchases", newCustomer.AccessToken, nil},
		{"matching purchase belongs to another customer", alice.AccessToken, url.Values{"group": {"upcoming"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, page := e.list(t, tc.token, tc.query)
			if w.Code != http.StatusOK || page.Orders == nil || len(page.Orders) != 0 || page.NextCursor != nil {
				t.Fatalf("empty history: %d %s", w.Code, w.Body)
			}
			var body map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || string(body["next_cursor"]) != "null" {
				t.Fatalf("empty history must include a null next_cursor: %s", w.Body)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Error("empty order history must not be cached")
			}
		})
	}
}

func TestOrdersPaginateAndFilterOverHTTP(t *testing.T) {
	e := newOrdersEnv(t)
	alice := e.login(t, rbacCustomerPhone)
	at := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	var want []string
	for i, s := range []enum.OrderStatus{enum.OrderStatusCompleted, enum.OrderStatusNoShow, enum.OrderStatusPaid, enum.OrderStatusReady, enum.OrderStatusCancelled} {
		want = append([]string{e.addOrder(t, alice.User.ID, s, at.Add(time.Duration(i)*time.Hour))}, want...)
	}

	var got []string
	q := url.Values{"limit": {"2"}}
	for {
		w, body := e.list(t, alice.AccessToken, q)
		if w.Code != http.StatusOK {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		for _, o := range body.Orders {
			got = append(got, o.ID)
		}
		if body.NextCursor == nil {
			break
		}
		q.Set("cursor", *body.NextCursor)
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("pages: got %v, want %v", got, want)
	}

	_, body := e.list(t, alice.AccessToken, url.Values{"group": {"upcoming"}})
	if len(body.Orders) != 2 || body.Orders[0].Status != "ready" || body.Orders[1].Status != "paid" {
		t.Fatalf("upcoming: %+v", body.Orders)
	}
	_, body = e.list(t, alice.AccessToken, url.Values{"status": {"no_show,completed"}})
	if len(body.Orders) != 2 || body.Orders[0].Group != "past" {
		t.Fatalf("status filter: %+v", body.Orders)
	}

	w, _ := e.list(t, alice.AccessToken, url.Values{"limit": {"500"}, "group": {"soon"}})
	if w.Code != http.StatusBadRequest || decodeError(t, w).Code != exception.CodeBadRequest ||
		!strings.Contains(w.Body.String(), `"limit"`) || !strings.Contains(w.Body.String(), `"group"`) {
		t.Fatalf("bad query: %d %s", w.Code, w.Body.String())
	}
}
