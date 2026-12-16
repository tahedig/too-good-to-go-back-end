package seedmedia

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
)

const (
	URLPrefix         = "/seed-media/"
	maxSVGCacheItems  = 512
)

type cachedSVG struct {
	data []byte
	etag string
}

var (
	svgCacheMu sync.RWMutex
	svgCache   = make(map[string]cachedSVG)
)

// URL returns the public path for a seed media asset name (e.g. "store-bakery-valiasr-logo.svg").
// If baseURL is non-empty, it prefixes the path (trimmed of trailing slash).
func URL(baseURL, name string) string {
	clean := path.Base(strings.TrimSpace(name))
	p := URLPrefix + clean
	if base := strings.TrimRight(strings.TrimSpace(baseURL), "/"); base != "" {
		return base + p
	}
	return p
}

// GinHandler serves thematic, deterministic SVG illustrations for "<name>.svg" assets.
func GinHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		name := path.Base(strings.TrimSpace(c.Param("name")))
		if name == "" || name == "." || !strings.HasSuffix(strings.ToLower(name), ".svg") {
			c.Status(http.StatusNotFound)
			return
		}

		entry := renderCachedSVG(name)
		c.Header("Content-Type", "image/svg+xml; charset=utf-8")
		c.Header("Cache-Control", "public, max-age=86400")
		c.Header("ETag", entry.etag)
		if c.GetHeader("If-None-Match") == entry.etag {
			c.Status(http.StatusNotModified)
			return
		}
		if c.Request.Method == http.MethodHead {
			c.Status(http.StatusOK)
			return
		}
		c.Data(http.StatusOK, "image/svg+xml; charset=utf-8", entry.data)
	}
}

type themeSpec struct {
	bg1, bg2, accent string
	label            string
	artwork          string
}

// RenderSVG returns a deterministic, thematic SVG illustration for the given asset name.
func RenderSVG(name string) []byte {
	return renderCachedSVG(name).data
}

func renderCachedSVG(name string) cachedSVG {
	svgCacheMu.RLock()
	if cached, ok := svgCache[name]; ok {
		svgCacheMu.RUnlock()
		return cached
	}
	svgCacheMu.RUnlock()

	w, h := dimensionsFor(name)
	spec := pickTheme(name)

	var body string
	if strings.HasPrefix(strings.ToLower(name), "store-") && !strings.Contains(strings.ToLower(name), "-logo") {
		body = renderBannerSVG(w, h, spec)
	} else if w != h {
		body = renderOfferSVG(w, h, spec)
	} else {
		body = renderSquareSVG(w, h, spec)
	}

	data := []byte(body)
	sum := sha256.Sum256(data)
	entry := cachedSVG{
		data: data,
		etag: `"` + hex.EncodeToString(sum[:8]) + `"`,
	}

	svgCacheMu.Lock()
	if len(svgCache) >= maxSVGCacheItems {
		clear(svgCache)
	}
	svgCache[name] = entry
	svgCacheMu.Unlock()
	return entry
}

func dimensionsFor(name string) (int, int) {
	lower := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lower, "user-"):
		return 256, 256
	case strings.HasPrefix(lower, "category-"):
		return 128, 128
	case strings.Contains(lower, "-logo"):
		return 256, 256
	case strings.HasPrefix(lower, "store-"):
		return 800, 500
	default:
		return 600, 400
	}
}

func pickTheme(name string) themeSpec {
	lower := strings.ToLower(name)
	sum := sha256.Sum256([]byte(name))
	variant := int(sum[0]) % 3

	switch {
	case strings.HasPrefix(lower, "user-admin"):
		return themeSpec{bg1: "#1e293b", bg2: "#334155", accent: "#f59e0b", label: "ADMIN", artwork: artAvatar("#fbbf24", true)}
	case strings.HasPrefix(lower, "user-vendor"):
		return themeSpec{bg1: "#065f46", bg2: "#047857", accent: "#fde68a", label: "VENDOR", artwork: artAvatar("#34d399", true)}
	case strings.HasPrefix(lower, "user-"):
		colors := []string{"#38bdf8", "#a78bfa", "#fb7185"}
		return themeSpec{bg1: "#1d4ed8", bg2: "#3b82f6", accent: "#e0f2fe", label: "USER", artwork: artAvatar(colors[variant], false)}

	case strings.Contains(lower, "2002") || strings.Contains(lower, "croissant"):
		return themeSpec{bg1: "#78350f", bg2: "#b45309", accent: "#fde68a", label: "PASTRY", artwork: artBakery()}
	case strings.Contains(lower, "2003") || strings.Contains(lower, "2011") || strings.Contains(lower, "sweets-desserts"):
		return themeSpec{bg1: "#831843", bg2: "#be185d", accent: "#fbcfe8", label: "CAKE", artwork: artCake()}
	case strings.Contains(lower, "bakery") || strings.Contains(lower, "2001") || strings.Contains(lower, "2004") || strings.Contains(lower, "2005") || strings.Contains(lower, "tpl-001") || strings.Contains(lower, "template-001"):
		return themeSpec{bg1: "#92400e", bg2: "#d97706", accent: "#fef3c7", label: "BAKERY", artwork: artBakery()}

	case strings.Contains(lower, "2008") || strings.Contains(lower, "sandwich"):
		return themeSpec{bg1: "#9a3412", bg2: "#ea580c", accent: "#ffedd5", label: "SANDWICH", artwork: artBurger()}
	case strings.Contains(lower, "burger") || strings.Contains(lower, "fastfood") || strings.Contains(lower, "2009"):
		return themeSpec{bg1: "#991b1b", bg2: "#dc2626", accent: "#fef08a", label: "BURGER", artwork: artBurger()}
	case strings.Contains(lower, "pizza") || strings.Contains(lower, "2006") || strings.Contains(lower, "2007") || strings.Contains(lower, "template-002"):
		return themeSpec{bg1: "#991b1b", bg2: "#e11d48", accent: "#fde047", label: "PIZZA", artwork: artPizza()}

	case strings.Contains(lower, "2012") || strings.Contains(lower, "breakfast"):
		return themeSpec{bg1: "#b45309", bg2: "#f59e0b", accent: "#fef9c3", label: "BREAKFAST", artwork: artBreakfast()}
	case strings.Contains(lower, "2013") || strings.Contains(lower, "juice") || strings.Contains(lower, "drinks"):
		return themeSpec{bg1: "#0e7490", bg2: "#06b6d4", accent: "#cffafe", label: "DRINKS", artwork: artDrink()}
	case strings.Contains(lower, "cafe") || strings.Contains(lower, "2010") || strings.Contains(lower, "template-003"):
		return themeSpec{bg1: "#451a03", bg2: "#78350f", accent: "#fde68a", label: "CAFE", artwork: artCoffee()}

	case strings.Contains(lower, "dairy"):
		return themeSpec{bg1: "#0369a1", bg2: "#38bdf8", accent: "#f0f9ff", label: "DAIRY", artwork: artDairy()}
	case strings.Contains(lower, "fruit-veg"):
		return themeSpec{bg1: "#15803d", bg2: "#22c55e", accent: "#dcfce7", label: "PRODUCE", artwork: artGrocery()}
	case strings.Contains(lower, "supermarket") || strings.Contains(lower, "2014") || strings.Contains(lower, "2015") || strings.Contains(lower, "2016") || strings.Contains(lower, "2017") || strings.Contains(lower, "template-004"):
		return themeSpec{bg1: "#065f46", bg2: "#10b981", accent: "#d1fae5", label: "MARKET", artwork: artGrocery()}

	case strings.Contains(lower, "salad") || strings.Contains(lower, "vegetarian") || strings.Contains(lower, "2022"):
		return themeSpec{bg1: "#166534", bg2: "#16a34a", accent: "#bbf7d0", label: "SALAD", artwork: artSalad()}
	case strings.Contains(lower, "protein"):
		return themeSpec{bg1: "#7f1d1d", bg2: "#b91c1c", accent: "#fecaca", label: "PROTEIN", artwork: artRestaurant()}
	case strings.Contains(lower, "nuts-snacks"):
		return themeSpec{bg1: "#713f12", bg2: "#a16207", accent: "#fef08a", label: "SNACKS", artwork: artSalad()}
	case strings.Contains(lower, "international"):
		return themeSpec{bg1: "#312e81", bg2: "#4f46e5", accent: "#e0e7ff", label: "WORLD", artwork: artRestaurant()}
	case strings.Contains(lower, "iranian") || strings.Contains(lower, "homemade") || strings.Contains(lower, "2018") || strings.Contains(lower, "2019") || strings.Contains(lower, "2020") || strings.Contains(lower, "2021") || strings.Contains(lower, "template-005"):
		return themeSpec{bg1: "#7c2d12", bg2: "#c2410c", accent: "#fde047", label: "IRANIAN", artwork: artIranianDish()}
	default:
		return themeSpec{bg1: "#0f766e", bg2: "#14b8a6", accent: "#ccfbf1", label: "FOOD", artwork: artRestaurant()}
	}
}

func renderSquareSVG(w, h int, s themeSpec) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 200 200">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%%" stop-color="%s"/>
      <stop offset="100%%" stop-color="%s"/>
    </linearGradient>
  </defs>
  <rect width="200" height="200" rx="28" fill="url(#bg)"/>
  <circle cx="165" cy="35" r="42" fill="#ffffff" fill-opacity="0.08"/>
  <circle cx="35" cy="170" r="50" fill="#ffffff" fill-opacity="0.06"/>
  <circle cx="100" cy="96" r="64" fill="#ffffff" fill-opacity="0.14"/>
  <g transform="translate(40,36) scale(1.2)">%s</g>
</svg>`, w, h, s.bg1, s.bg2, s.artwork)
}

func renderBannerSVG(w, h int, s themeSpec) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 800 500">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%%" stop-color="%s"/>
      <stop offset="100%%" stop-color="%s"/>
    </linearGradient>
  </defs>
  <rect width="800" height="500" fill="url(#bg)"/>
  <circle cx="680" cy="90" r="140" fill="#ffffff" fill-opacity="0.08"/>
  <circle cx="120" cy="420" r="160" fill="#ffffff" fill-opacity="0.07"/>
  <!-- Storefront awning -->
  <path d="M0 0 H800 V72 Q750 102 700 72 Q650 102 600 72 Q550 102 500 72 Q450 102 400 72 Q350 102 300 72 Q250 102 200 72 Q150 102 100 72 Q50 102 0 72 Z" fill="#ffffff" fill-opacity="0.16"/>
  <circle cx="400" cy="270" r="155" fill="#ffffff" fill-opacity="0.16"/>
  <g transform="translate(260,130) scale(2.8)">%s</g>
</svg>`, w, h, s.bg1, s.bg2, s.artwork)
}

func renderOfferSVG(w, h int, s themeSpec) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 600 400">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%%" stop-color="%s"/>
      <stop offset="100%%" stop-color="%s"/>
    </linearGradient>
  </defs>
  <rect width="600" height="400" fill="url(#bg)"/>
  <circle cx="520" cy="70" r="110" fill="#ffffff" fill-opacity="0.08"/>
  <circle cx="80" cy="340" r="120" fill="#ffffff" fill-opacity="0.07"/>
  <ellipse cx="300" cy="318" rx="145" ry="22" fill="#000000" fill-opacity="0.18"/>
  <circle cx="300" cy="200" r="132" fill="#ffffff" fill-opacity="0.15"/>
  <g transform="translate(185,85) scale(2.3)">%s</g>
</svg>`, w, h, s.bg1, s.bg2, s.artwork)
}

func artAvatar(shirt string, badge bool) string {
	b := ""
	if badge {
		b = `<circle cx="78" cy="22" r="11" fill="#f59e0b" stroke="#ffffff" stroke-width="2.5"/><path d="M73 22 l3 3 l7 -7" fill="none" stroke="#ffffff" stroke-width="2.5" stroke-linecap="round"/>`
	}
	return fmt.Sprintf(`<circle cx="50" cy="36" r="18" fill="#fde68a"/>
  <path d="M32 34 C32 18, 68 18, 68 34 C62 27, 38 27, 32 34 Z" fill="#1e293b"/>
  <path d="M20 88 C20 64, 80 64, 80 88 Z" fill="%s"/>%s`, shirt, b)
}

func artBakery() string {
	return `<ellipse cx="50" cy="56" rx="36" ry="20" fill="#f59e0b" stroke="#fef3c7" stroke-width="3"/>
  <path d="M24 52 Q36 38 42 54 M44 46 Q50 34 56 46 M58 54 Q64 38 76 52" fill="none" stroke="#92400e" stroke-width="3" stroke-linecap="round"/>
  <ellipse cx="32" cy="72" rx="18" ry="9" fill="#fbbf24" stroke="#fef3c7" stroke-width="2"/>
  <ellipse cx="68" cy="72" rx="18" ry="9" fill="#f59e0b" stroke="#fef3c7" stroke-width="2"/>`
}

func artCake() string {
	return `<path d="M22 48 L78 34 L78 72 L22 72 Z" fill="#fbcfe8" stroke="#ffffff" stroke-width="2.5" stroke-linejoin="round"/>
  <path d="M22 56 L78 48 L78 55 L22 63 Z" fill="#be185d"/>
  <path d="M22 48 L78 34 L50 26 Z" fill="#fdf2f8"/>
  <circle cx="52" cy="32" r="6" fill="#e11d48"/>`
}

func artPizza() string {
	return `<path d="M50 14 L84 78 Q50 92 16 78 Z" fill="#fde047" stroke="#ffffff" stroke-width="2.5" stroke-linejoin="round"/>
  <path d="M16 78 Q50 92 84 78 L80 86 Q50 100 20 86 Z" fill="#d97706"/>
  <circle cx="48" cy="48" r="7" fill="#dc2626"/>
  <circle cx="62" cy="66" r="7" fill="#dc2626"/>
  <circle cx="36" cy="68" r="6" fill="#dc2626"/>
  <ellipse cx="52" cy="60" rx="5" ry="3" fill="#16a34a" transform="rotate(-25 52 60)"/>`
}

func artBurger() string {
	return `<path d="M20 44 C20 22, 80 22, 80 44 Z" fill="#f59e0b" stroke="#fef3c7" stroke-width="2"/>
  <circle cx="38" cy="32" r="2" fill="#fef3c7"/><circle cx="54" cy="29" r="2" fill="#fef3c7"/><circle cx="64" cy="35" r="2" fill="#fef3c7"/>
  <path d="M18 49 Q34 43 50 49 Q66 55 82 49" fill="none" stroke="#4ade80" stroke-width="5" stroke-linecap="round"/>
  <rect x="20" y="54" width="60" height="11" rx="5" fill="#78350f"/>
  <polygon points="28,54 44,54 36,64" fill="#facc15"/>
  <rect x="22" y="68" width="56" height="12" rx="6" fill="#d97706"/>`
}

func artCoffee() string {
	return `<path d="M26 40 H70 V64 C70 78, 26 78, 26 64 Z" fill="#ffffff"/>
  <path d="M70 45 H79 C86 45, 86 60, 79 60 H70" fill="none" stroke="#ffffff" stroke-width="4"/>
  <ellipse cx="48" cy="80" rx="32" ry="6" fill="#fde68a"/>
  <path d="M38 28 Q34 20 40 14 M50 28 Q46 20 52 14 M60 28 Q56 20 62 14" fill="none" stroke="#fef3c7" stroke-width="3" stroke-linecap="round"/>`
}

func artBreakfast() string {
	return `<ellipse cx="50" cy="54" rx="34" ry="26" fill="#ffffff"/>
  <circle cx="48" cy="54" r="12" fill="#f59e0b"/>
  <circle cx="44" cy="50" r="3" fill="#fef3c7"/>
  <rect x="64" y="24" width="18" height="22" rx="4" fill="#d97706" stroke="#fef3c7" stroke-width="2"/>`
}

func artDrink() string {
	return `<path d="M34 32 H66 L60 84 H40 Z" fill="#fef08a" stroke="#ffffff" stroke-width="3" stroke-linejoin="round"/>
  <path d="M54 32 L64 12 L74 12" fill="none" stroke="#ffffff" stroke-width="3.5" stroke-linecap="round"/>
  <circle cx="34" cy="32" r="10" fill="#fb923c" stroke="#ffffff" stroke-width="2"/>`
}

func artDairy() string {
	return `<path d="M36 24 H56 L60 36 V82 H32 V36 Z" fill="#ffffff" stroke="#bae6fd" stroke-width="2.5"/>
  <rect x="34" y="48" width="24" height="16" fill="#38bdf8"/>
  <polygon points="56,64 84,64 78,82 56,82" fill="#fde047"/>`
}

func artGrocery() string {
	return `<path d="M22 44 H78 L72 82 H28 Z" fill="#fef3c7" stroke="#ffffff" stroke-width="2.5" stroke-linejoin="round"/>
  <path d="M36 44 C36 26, 64 26, 64 44" fill="none" stroke="#ffffff" stroke-width="3.5"/>
  <circle cx="38" cy="40" r="10" fill="#ef4444"/>
  <circle cx="56" cy="38" r="11" fill="#22c55e"/>
  <path d="M64 26 L72 42 L60 44 Z" fill="#f97316"/>`
}

func artSalad() string {
	return `<path d="M18 52 H82 C82 76, 18 76, 18 52 Z" fill="#ffffff"/>
  <circle cx="36" cy="46" r="12" fill="#4ade80"/>
  <circle cx="52" cy="42" r="13" fill="#22c55e"/>
  <circle cx="66" cy="47" r="11" fill="#86efac"/>
  <circle cx="46" cy="46" r="5" fill="#ef4444"/>
  <circle cx="62" cy="44" r="5" fill="#ef4444"/>`
}

func artIranianDish() string {
	return `<ellipse cx="50" cy="58" rx="36" ry="22" fill="#ffffff"/>
  <path d="M24 58 C24 36, 76 36, 76 58 Z" fill="#fef9c3"/>
  <path d="M36 44 C44 36, 56 36, 64 44 Z" fill="#f59e0b"/>
  <rect x="26" y="60" width="48" height="8" rx="4" fill="#7c2d12"/>
  <circle cx="34" cy="56" r="3" fill="#dc2626"/>
  <circle cx="66" cy="56" r="3" fill="#dc2626"/>`
}

func artRestaurant() string {
	return `<circle cx="50" cy="54" r="28" fill="#ffffff"/>
  <circle cx="50" cy="54" r="20" fill="#fde68a"/>
  <rect x="16" y="28" width="4" height="48" rx="2" fill="#ffffff"/>
  <rect x="80" y="28" width="4" height="48" rx="2" fill="#ffffff"/>`
}
