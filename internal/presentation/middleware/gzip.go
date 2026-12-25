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

// Gzip compresses JSON, text, and SVG responses >= 1KB when the client
// advertises gzip support. Range/206 responses, upgrades, and smaller or
// non-compressible payloads are written uncompressed. Vary: Accept-Encoding is
// set on responses even when compression is skipped so caches key properly.
func Gzip() gin.HandlerFunc {
	return func(c *gin.Context) {
		addVaryHeader(c.Writer.Header(), "Accept-Encoding")
		if c.Request.Method == http.MethodHead ||
			!strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") ||
			strings.Contains(c.GetHeader("Connection"), "Upgrade") ||
			c.GetHeader("Range") != "" {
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
	minBytes    int
	buf         []byte
	gz          *gzip.Writer
	statusCode  int
	wroteHeader bool
	decided     bool
	compress    bool
}

func (w *gzipResponseWriter) Status() int {
	if w.statusCode != 0 {
		return w.statusCode
	}
	return w.ResponseWriter.Status()
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	w.statusCode = code
	if code == http.StatusNoContent ||
		code == http.StatusNotModified ||
		code == http.StatusPartialContent {
		w.decided = true
		w.compress = false
		w.writeHeaderOnce()
	}
}

func (w *gzipResponseWriter) WriteHeaderNow() {
	if !w.decided {
		w.startUncompressed()
		return
	}
	w.writeHeaderOnce()
	w.ResponseWriter.WriteHeaderNow()
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.decided {
		if w.Header().Get("Content-Encoding") != "" ||
			!isCompressibleContentType(w.Header().Get("Content-Type")) {
			w.startUncompressed()
			return w.ResponseWriter.Write(p)
		}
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
	if w.compress {
		return w.gz.Write(p)
	}
	return w.ResponseWriter.Write(p)
}

func (w *gzipResponseWriter) Flush() {
	if !w.decided {
		w.startUncompressed()
	}
	if w.gz != nil {
		_ = w.gz.Flush()
	}
	w.ResponseWriter.Flush()
}

func (w *gzipResponseWriter) startUncompressed() {
	w.decided = true
	w.compress = false
	w.writeHeaderOnce()
	if len(w.buf) > 0 {
		_, _ = w.ResponseWriter.Write(w.buf)
		w.buf = nil
	}
}

func (w *gzipResponseWriter) startCompression() {
	w.decided = true
	w.compress = true
	h := w.Header()
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	addVaryHeader(h, "Accept-Encoding")
	w.writeHeaderOnce()
	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(w.ResponseWriter)
	w.gz = gz
}

func (w *gzipResponseWriter) writeHeaderOnce() {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	if w.statusCode != 0 {
		w.ResponseWriter.WriteHeader(w.statusCode)
	}
}

func (w *gzipResponseWriter) close() {
	if !w.decided {
		if len(w.buf) > 0 {
			w.startUncompressed()
		} else {
			w.decided = true
			w.writeHeaderOnce()
		}
		return
	}
	if w.gz != nil {
		_ = w.gz.Close()
		w.gz.Reset(io.Discard)
		gzipWriterPool.Put(w.gz)
		w.gz = nil
	}
}

func isCompressibleContentType(ct string) bool {
	if ct == "" {
		return false
	}
	mediaType, _, _ := strings.Cut(ct, ";")
	mediaType = strings.TrimSpace(strings.ToLower(mediaType))
	return mediaType == "application/json" ||
		strings.HasSuffix(mediaType, "+json") ||
		strings.HasPrefix(mediaType, "text/") ||
		mediaType == "image/svg+xml"
}

func addVaryHeader(h http.Header, value string) {
	for _, existing := range h.Values("Vary") {
		for _, token := range strings.Split(existing, ",") {
			if strings.EqualFold(strings.TrimSpace(token), value) {
				return
			}
		}
	}
	h.Add("Vary", value)
}
