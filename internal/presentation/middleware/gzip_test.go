package middleware_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/tahedig/too-good-to-go/backend/internal/presentation/middleware"
)

func TestGzipMiddleware(t *testing.T) {
	gin.SetMode(gin.ReleaseMode)
	bigPayload := strings.Repeat("a", 2048)

	r := gin.New()
	r.Use(middleware.Gzip())

	r.GET("/json", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(`{"data":"`+bigPayload+`"}`))
	})
	r.GET("/text", func(c *gin.Context) {
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(bigPayload))
	})
	r.GET("/svg", func(c *gin.Context) {
		c.Data(http.StatusOK, "image/svg+xml", []byte("<svg>"+bigPayload+"</svg>"))
	})
	r.GET("/small", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/json", []byte(`{"ok":true}`))
	})
	r.GET("/binary", func(c *gin.Context) {
		c.Data(http.StatusOK, "image/png", []byte(bigPayload))
	})
	r.GET("/partial", func(c *gin.Context) {
		c.Header("Content-Range", "bytes 0-2047/4096")
		c.Data(http.StatusPartialContent, "text/plain", []byte(bigPayload))
	})
	r.GET("/flush", func(c *gin.Context) {
		c.Header("Content-Type", "text/plain")
		c.Status(http.StatusOK)
		_, _ = c.Writer.Write([]byte("chunk1"))
		c.Writer.Flush()
		_, _ = c.Writer.Write([]byte("chunk2"))
	})

	t.Run("compresses large JSON, text, and SVG", func(t *testing.T) {
		for _, path := range []string{"/json", "/text", "/svg"} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Accept-Encoding", "gzip")
			r.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Fatalf("%s: expected 200, got %d", path, w.Code)
			}
			if got := w.Header().Get("Content-Encoding"); got != "gzip" {
				t.Fatalf("%s: expected gzip Content-Encoding, got %q", path, got)
			}
			if !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
				t.Fatalf("%s: expected Vary: Accept-Encoding, got %q", path, w.Header().Values("Vary"))
			}
			gr, err := gzip.NewReader(w.Body)
			if err != nil {
				t.Fatalf("%s: invalid gzip body: %v", path, err)
			}
			body, err := io.ReadAll(gr)
			_ = gr.Close()
			if err != nil {
				t.Fatalf("%s: read gzip body: %v", path, err)
			}
			if !strings.Contains(string(body), bigPayload) {
				t.Fatalf("%s: decompressed body missing payload", path)
			}
		}
	})

	t.Run("skips compression but sets Vary for small, binary, no-gzip, 206, and Range", func(t *testing.T) {
		cases := []struct {
			name   string
			path   string
			header map[string]string
			code   int
		}{
			{name: "small json", path: "/small", header: map[string]string{"Accept-Encoding": "gzip"}, code: http.StatusOK},
			{name: "binary png", path: "/binary", header: map[string]string{"Accept-Encoding": "gzip"}, code: http.StatusOK},
			{name: "no accept-encoding", path: "/json", header: nil, code: http.StatusOK},
			{name: "206 partial content", path: "/partial", header: map[string]string{"Accept-Encoding": "gzip"}, code: http.StatusPartialContent},
			{name: "range request", path: "/text", header: map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-100"}, code: http.StatusOK},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				w := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, tc.path, nil)
				for k, v := range tc.header {
					req.Header.Set(k, v)
				}
				r.ServeHTTP(w, req)

				if w.Code != tc.code {
					t.Fatalf("expected %d, got %d", tc.code, w.Code)
				}
				if got := w.Header().Get("Content-Encoding"); got != "" {
					t.Fatalf("expected no Content-Encoding, got %q", got)
				}
				if !strings.Contains(w.Header().Get("Vary"), "Accept-Encoding") {
					t.Fatalf("expected Vary: Accept-Encoding, got %q", w.Header().Values("Vary"))
				}
			})
		}
	})

	t.Run("handles Flush cleanly", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/flush", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w.Code)
		}
		if got := w.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("expected flushed small response to be uncompressed, got %q", got)
		}
		if got := w.Body.String(); got != "chunk1chunk2" {
			t.Fatalf("expected chunk1chunk2, got %q", got)
		}
	})
}
