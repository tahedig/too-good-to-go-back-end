package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

const gzipMinBytes = 1024

var gzipWriterPool = sync.Pool{
	New: func() any {
		w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression)
		return w
	},
}

// Gzip compresses responses >= 1KB when the client advertises gzip support.
// Smaller responses are written uncompressed to avoid compression overhead on
// tiny payloads (e.g. /health or 204 No Content).
func Gzip() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodHead ||
			!strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") ||
			strings.Contains(c.GetHeader("Connection"), "Upgrade") {
			c.Next()
			return
		}

		origWriter := c.Writer
		gw := &gzipResponseWriter{
			ResponseWriter: origWriter,
			minBytes:       gzipMinBytes,
		}
		c.Writer = gw
		defer func() {
			gw.close()
			c.Writer = origWriter
		}()
		c.Next()
	}
}

type gzipResponseWriter struct {
	gin.ResponseWriter
	minBytes int
	buf      []byte
	gz       *gzip.Writer
	decided  bool
	compress bool
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if code == http.StatusNoContent || code == http.StatusNotModified {
		w.decided = true
		w.compress = false
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.decided {
		if w.Header().Get("Content-Encoding") != "" {
			w.decided = true
			w.compress = false
		} else {
			w.buf = append(w.buf, p...)
			if len(w.buf) < w.minBytes {
				return len(p), nil
			}
			w.startCompression()
			_, err := w.gz.Write(w.buf)
			w.buf = nil
			if err != nil {
				return 0, err
			}
			return len(p), nil
		}
	}
	if w.compress {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *gzipResponseWriter) startCompression() {
	w.decided = true
	w.compress = true
	h := w.Header()
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	h.Add("Vary", "Accept-Encoding")
	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(w.ResponseWriter)
	w.gz = gz
}

func (w *gzipResponseWriter) close() {
	if !w.decided && len(w.buf) > 0 {
		_, _ = w.ResponseWriter.Write(w.buf)
		w.buf = nil
		return
	}
	if w.gz != nil {
		_ = w.gz.Close()
		w.gz.Reset(io.Discard)
		gzipWriterPool.Put(w.gz)
		w.gz = nil
	}
}
