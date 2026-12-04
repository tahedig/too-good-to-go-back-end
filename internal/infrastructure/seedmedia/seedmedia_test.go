package seedmedia

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRenderSVGProducesThematicIllustrations(t *testing.T) {
	pizza := string(RenderSVG("store-pizza-araz-logo.svg"))
	bakery := string(RenderSVG("store-bakery-valiasr-logo.svg"))
	if !strings.Contains(pizza, "<svg") || !strings.Contains(bakery, "<svg") {
		t.Fatal("expected valid SVG markup")
	}
	if pizza == bakery {
		t.Fatal("expected distinct thematic artwork for pizza and bakery")
	}
}

func TestGinHandlerServesSVGAndRejectsInvalid(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET(URLPrefix+":name", GinHandler())
	r.HEAD(URLPrefix+":name", GinHandler())

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/seed-media/offer-pizza-araz-2006.svg", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /seed-media/offer-pizza-araz-2006.svg status = %d", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Fatalf("Content-Type = %q, want image/svg+xml", ct)
	}
	if !strings.Contains(w.Body.String(), "<svg") {
		t.Fatal("expected SVG body")
	}

	wHead := httptest.NewRecorder()
	r.ServeHTTP(wHead, httptest.NewRequest(http.MethodHead, "/seed-media/user-admin.svg", nil))
	if wHead.Code != http.StatusOK {
		t.Fatalf("HEAD /seed-media/user-admin.svg status = %d", wHead.Code)
	}

	wBad := httptest.NewRecorder()
	r.ServeHTTP(wBad, httptest.NewRequest(http.MethodGet, "/seed-media/not-an-image.txt", nil))
	if wBad.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for non-svg, got %d", wBad.Code)
	}
}
