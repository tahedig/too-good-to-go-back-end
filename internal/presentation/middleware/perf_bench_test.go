package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
)

type benchSessionService struct {
	delay time.Duration
}

func (s *benchSessionService) Login(context.Context, string) (*serviceinterface.AuthResult, error) {
	return nil, nil
}

func (s *benchSessionService) Authenticate(context.Context, string) (*model.User, error) {
	time.Sleep(s.delay)
	return &model.User{
		ID:     "11111111-1111-1111-1111-111111111111",
		Role:   enum.RoleVendor,
		Status: model.UserStatusActive,
	}, nil
}

func BenchmarkPerfVendorDoubleAuthPipeline(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	sessions := &benchSessionService{delay: 1 * time.Millisecond}
	authMW := NewAuthMiddleware(sessions)
	resolveDBID := func(context.Context, string) (int64, error) {
		time.Sleep(1 * time.Millisecond)
		return 42, nil
	}
	userAuth := NewHybridUserAuth(sessions, resolveDBID, NewDevUserAuth(nil, false))

	r := gin.New()
	r.GET("/vendor/dashboard", authMW.Authenticate(), authMW.RequireRoles(enum.RoleVendor), userAuth.Optional(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, "/vendor/dashboard", nil)
		req.Header.Set("Authorization", "Bearer dummy.jwt.token")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			b.Fatalf("status=%d", w.Code)
		}
	}
}
