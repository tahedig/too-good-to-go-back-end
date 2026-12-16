package router

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
)

func BenchmarkPerfHealthRequestLogger(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	log := slog.New(slog.NewJSONHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelInfo}))
	r := gin.New()
	r.Use(middleware.RequestID(), middleware.RequestLogger(log))
	r.GET(bootstrap.HealthPath, func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, bootstrap.HealthPath, nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
	}
}

type benchHealthHandler struct{}

func (benchHealthHandler) Health(c *gin.Context) { c.Status(http.StatusOK) }

type benchAuthHandler struct{}

func (benchAuthHandler) RequestOTP(*gin.Context) {}
func (benchAuthHandler) VerifyOTP(*gin.Context)  {}

func BenchmarkPerfLargeJSONResponse(b *testing.B) {
	gin.SetMode(gin.ReleaseMode)
	payload := map[string]any{
		"items": strings.Split(strings.Repeat("surprise-bag-item-description-persian-bakery,", 200), ","),
	}
	cfg := &bootstrap.Config{AppEnv: bootstrap.EnvDevelopment}
	log := slog.New(slog.NewJSONHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	r, err := New(cfg, log, middleware.NewErrorHandler(log), nil, nil, Handlers{
		Health: benchHealthHandler{},
		Auth:   benchAuthHandler{},
	})
	if err != nil {
		b.Fatal(err)
	}
	r.GET("/bench-json", func(c *gin.Context) {
		c.JSON(http.StatusOK, payload)
	})

	b.ResetTimer()
	var totalBytes int64
	for i := 0; i < b.N; i++ {
		req := httptest.NewRequest(http.MethodGet, "/bench-json", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		totalBytes += int64(w.Body.Len())
	}
	b.ReportMetric(float64(totalBytes)/float64(b.N), "bytes/resp")
}
