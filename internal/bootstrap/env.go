package bootstrap

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"github.com/tahedig/too-good-to-go/backend/pkg/validation"
)

type Config struct {
	AppEnv string

	HTTPHost            string
	HTTPPort            int
	HTTPReadTimeout     time.Duration
	HTTPWriteTimeout    time.Duration
	HTTPIdleTimeout     time.Duration
	HTTPShutdownTimeout time.Duration
	// HTTPMaxBodyBytes caps request bodies; larger ones get 413.
	HTTPMaxBodyBytes int64

	HealthCheckTimeout time.Duration

	LogLevel string

	OTPLength      int
	OTPTTL         time.Duration
	OTPMaxAttempts int
	// OTPResendCooldown is the minimum gap between two codes for one phone.
	OTPResendCooldown time.Duration
	// OTPExposeCode enables debug responses outside production. With Ferzz it
	// is limited to staging and the configured test phones (E.164).
	OTPExposeCode       bool
	OTPExposeCodePhones []string
	SMSProvider         string
	FerzzAccessToken    string

	// AuthRateLimit requests per AuthRateWindow are allowed per client IP on
	// the /auth/otp endpoints.
	AuthRateLimit  int
	AuthRateWindow time.Duration

	// LocationRateLimit requests per LocationRateWindow are allowed per client IP
	// on the public /locations endpoints.
	LocationRateLimit  int
	LocationRateWindow time.Duration

	// GeocodingProvider selects the location lookup backend ("local", "neshan",
	// or "nominatim"). Defaults to "local".
	GeocodingProvider string
	NeshanAPIKey      string
	GeocodingBaseURL  string
	GeocodingTimeout  time.Duration

	// RedisURL (redis://[:password@]host:port/db) stores OTPs and rate-limit
	// counters. Required outside development; when empty in development
	// they are kept in process memory.
	RedisURL string
	// RedisKeyPrefix namespaces every key, so environments can share a Redis.
	RedisKeyPrefix string

	// DatabaseURL configures PostgreSQL for users, orders, and catalogue endpoints.
	// Required outside development; when empty in development, data is kept in memory
	// and catalogue endpoints are not registered.
	DatabaseURL string

	// JWTSecret signs access tokens (HS256). Required outside development;
	// in development an ephemeral random secret is generated when unset.
	JWTSecret    string
	JWTIssuer    string
	JWTAccessTTL time.Duration

	// AdminPhones and VendorPhones (E.164) get that role when they log in for
	// the first time; every other new user is a customer.
	AdminPhones  []string
	VendorPhones []string

	// TrustedProxies is the list of proxy IPs/CIDRs allowed to set
	// X-Forwarded-For. Empty means no proxy is trusted.
	TrustedProxies []string

	// CORSAllowedOrigins are the browser origins (scheme://host[:port]) that
	// may call the API, e.g. the admin panel. Empty means no cross-origin
	// access. In development it defaults to the Vite dev server.
	CORSAllowedOrigins []string

	// MinIO / media upload configuration. When MinIOEndpoint is empty, uploaded
	// media is stored on local disk in MediaLocalDir and served under /media/.
	MinIOEndpoint  string
	MinIOAccessKey string
	MinIOSecretKey string
	MinIOBucket    string
	MinIOPublicURL string
	MinIOUseSSL    bool
	MediaLocalDir  string
	MediaMaxBytes  int64

	// EmbeddingProvider selects the vector embedding backend for semantic search
	// ("none", "openai", "gemini", or "ollama"). Defaults to "none" (keyword+trigram only).
	EmbeddingProvider string
	EmbeddingAPIKey   string
	EmbeddingBaseURL  string
	EmbeddingModel    string
	EmbeddingTimeout  time.Duration
	EmbeddingCacheTTL time.Duration

	// Sentry error monitoring configuration. When SentryDSN is empty, Sentry
	// operates as a no-op so development and tests do not require a DSN.
	SentryDSN              string
	SentryEnvironment      string
	SentryTracesSampleRate float64
	SentryDebug            bool
	SentrySendDefaultPII   bool
}

// Addr returns the host:port the HTTP server listens on.
func (c *Config) Addr() string {
	return net.JoinHostPort(c.HTTPHost, strconv.Itoa(c.HTTPPort))
}

func (c *Config) IsProduction() bool { return c.AppEnv == EnvProduction }

// LoadConfig reads configuration from the environment. If a .env file exists in
// the working directory it is loaded first, but real environment variables
// always win over values in the file.
func LoadConfig() (*Config, error) {
	if err := godotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load .env: %w", err)
	}

	p := &envParser{}
	cfg := &Config{
		AppEnv:                 p.oneOf("APP_ENV", EnvDevelopment, EnvDevelopment, EnvStaging, EnvProduction),
		HTTPHost:               p.string("HTTP_HOST", ""),
		HTTPPort:               p.port("HTTP_PORT", 8080),
		HTTPReadTimeout:        p.duration("HTTP_READ_TIMEOUT", 10*time.Second),
		HTTPWriteTimeout:       p.duration("HTTP_WRITE_TIMEOUT", 15*time.Second),
		HTTPIdleTimeout:        p.duration("HTTP_IDLE_TIMEOUT", 60*time.Second),
		HTTPShutdownTimeout:    p.duration("HTTP_SHUTDOWN_TIMEOUT", 10*time.Second),
		HTTPMaxBodyBytes:       int64(p.intRange("HTTP_MAX_BODY_BYTES", 1<<20, 1<<10, 64<<20)),
		HealthCheckTimeout:     p.duration("HEALTH_CHECK_TIMEOUT", 2*time.Second),
		LogLevel:               p.oneOf("LOG_LEVEL", "info", "debug", "info", "warn", "error"),
		OTPLength:              p.intRange("OTP_LENGTH", 6, 4, 8),
		OTPTTL:                 p.duration("OTP_TTL", 5*time.Minute),
		OTPMaxAttempts:         p.intRange("OTP_MAX_ATTEMPTS", 5, 1, 20),
		OTPResendCooldown:      p.duration("OTP_RESEND_COOLDOWN", time.Minute),
		OTPExposeCode:          p.bool("OTP_EXPOSE_CODE", false),
		OTPExposeCodePhones:    p.phones("OTP_EXPOSE_CODE_PHONES"),
		SMSProvider:            p.oneOf("SMS_PROVIDER", SMSProviderFake, SMSProviderFake, SMSProviderFerzz),
		FerzzAccessToken:       p.string("FERZZ_ACCESS_TOKEN", ""),
		AuthRateLimit:          p.intRange("AUTH_RATE_LIMIT", 20, 1, 10000),
		AuthRateWindow:         p.duration("AUTH_RATE_WINDOW", time.Minute),
		LocationRateLimit:      p.intRange("LOCATION_RATE_LIMIT", 60, 1, 10000),
		LocationRateWindow:     p.duration("LOCATION_RATE_WINDOW", time.Minute),
		GeocodingProvider:      p.oneOf("GEOCODING_PROVIDER", GeocodingProviderLocal, GeocodingProviderLocal, GeocodingProviderNeshan, GeocodingProviderNominatim),
		NeshanAPIKey:           p.string("NESHAN_API_KEY", ""),
		GeocodingBaseURL:       p.string("GEOCODING_BASE_URL", ""),
		GeocodingTimeout:       p.duration("GEOCODING_TIMEOUT", 5*time.Second),
		RedisURL:               p.string("REDIS_URL", ""),
		RedisKeyPrefix:         p.string("REDIS_KEY_PREFIX", "tgtg:"),
		DatabaseURL:            p.string("DATABASE_URL", ""),
		JWTSecret:              p.string("JWT_SECRET", ""),
		JWTIssuer:              p.string("JWT_ISSUER", AppName),
		JWTAccessTTL:           p.duration("JWT_ACCESS_TTL", time.Hour),
		AdminPhones:            p.phones("ADMIN_PHONES"),
		VendorPhones:           p.phones("VENDOR_PHONES"),
		TrustedProxies:         p.list("TRUSTED_PROXIES"),
		CORSAllowedOrigins:     p.origins("CORS_ALLOWED_ORIGINS"),
		MinIOEndpoint:          p.string("MINIO_ENDPOINT", ""),
		MinIOAccessKey:         p.string("MINIO_ACCESS_KEY", ""),
		MinIOSecretKey:         p.string("MINIO_SECRET_KEY", ""),
		MinIOBucket:            p.string("MINIO_BUCKET", "tgtg-media"),
		MinIOPublicURL:         p.string("MINIO_PUBLIC_URL", ""),
		MinIOUseSSL:            p.bool("MINIO_USE_SSL", false),
		MediaLocalDir:          p.string("MEDIA_LOCAL_DIR", "./uploads"),
		MediaMaxBytes:          int64(p.intRange("MEDIA_MAX_BYTES", 5<<20, 1<<10, 20<<20)),
		EmbeddingProvider:      p.oneOf("EMBEDDING_PROVIDER", "none", "none", "openai", "gemini", "ollama"),
		EmbeddingAPIKey:        p.string("EMBEDDING_API_KEY", ""),
		EmbeddingBaseURL:       p.string("EMBEDDING_BASE_URL", ""),
		EmbeddingModel:         p.string("EMBEDDING_MODEL", ""),
		EmbeddingTimeout:       p.duration("EMBEDDING_TIMEOUT", 3*time.Second),
		EmbeddingCacheTTL:      p.duration("EMBEDDING_CACHE_TTL", 24*time.Hour),
		SentryDSN:              p.string("SENTRY_DSN", ""),
		SentryEnvironment:      p.string("SENTRY_ENVIRONMENT", ""),
		SentryTracesSampleRate: p.floatRange("SENTRY_TRACES_SAMPLE_RATE", 0, 0, 1),
		SentryDebug:            p.bool("SENTRY_DEBUG", false),
		SentrySendDefaultPII:   p.bool("SENTRY_SEND_DEFAULT_PII", false),
	}
	if cfg.SentryEnvironment == "" {
		cfg.SentryEnvironment = cfg.AppEnv
	}
	if cfg.CORSAllowedOrigins == nil && cfg.AppEnv == EnvDevelopment {
		cfg.CORSAllowedOrigins = []string{DevFrontendOrigin}
	}
	p.jwtSecret(cfg)
	if cfg.RedisURL == "" && cfg.AppEnv != EnvDevelopment {
		p.errs = append(p.errs, errors.New("REDIS_URL is required when APP_ENV is not development"))
	}
	if cfg.DatabaseURL == "" && cfg.AppEnv != EnvDevelopment {
		p.errs = append(p.errs, errors.New("DATABASE_URL is required when APP_ENV is not development"))
	}
	if cfg.OTPExposeCode && cfg.IsProduction() {
		p.errs = append(p.errs, errors.New("OTP_EXPOSE_CODE must not be enabled in production"))
	}
	if cfg.SMSProvider == SMSProviderFerzz {
		if cfg.FerzzAccessToken == "" {
			p.errs = append(p.errs, errors.New("FERZZ_ACCESS_TOKEN is required when SMS_PROVIDER=ferzz"))
		}
		if cfg.OTPExposeCode && cfg.AppEnv != EnvStaging && !cfg.IsProduction() {
			p.errs = append(p.errs, errors.New("OTP_EXPOSE_CODE with SMS_PROVIDER=ferzz requires APP_ENV=staging"))
		}
		if cfg.OTPExposeCode && cfg.AppEnv == EnvStaging && len(cfg.OTPExposeCodePhones) == 0 {
			p.errs = append(p.errs, errors.New("OTP_EXPOSE_CODE_PHONES is required when exposing Ferzz codes in staging"))
		}
	}
	if cfg.GeocodingProvider == GeocodingProviderNeshan && cfg.NeshanAPIKey == "" {
		p.errs = append(p.errs, errors.New("NESHAN_API_KEY is required when GEOCODING_PROVIDER=neshan"))
	}

	if err := errors.Join(p.errs...); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

// envParser collects every problem so the developer sees all invalid
// variables at once instead of fixing them one by one.
type envParser struct {
	errs []error
}

// string returns def when the variable is unset or blank, so the empty
// placeholders copied from .env.example mean "use the default".
func (p *envParser) string(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func (p *envParser) oneOf(key, def string, allowed ...string) string {
	v := strings.ToLower(p.string(key, def))
	if v == "" {
		return def
	}
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	p.errs = append(p.errs, fmt.Errorf("%s=%q must be one of %v", key, v, allowed))
	return def
}

func (p *envParser) bool(key string, def bool) bool {
	raw := p.string(key, "")
	if raw == "" {
		return def
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		p.errs = append(p.errs, fmt.Errorf("%s=%q must be true or false", key, raw))
		return def
	}
	return b
}

func (p *envParser) port(key string, def int) int {
	raw := p.string(key, "")
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 65535 {
		p.errs = append(p.errs, fmt.Errorf("%s=%q must be a port number between 1 and 65535", key, raw))
		return def
	}
	return n
}

// phones parses a comma separated list of phone numbers into E.164.
func (p *envParser) phones(key string) []string {
	var out []string
	for _, raw := range p.list(key) {
		n, err := validation.NormalizePhone(raw)
		if err != nil {
			p.errs = append(p.errs, fmt.Errorf("%s contains an invalid phone number %q", key, raw))
			continue
		}
		out = append(out, n)
	}
	return out
}

const minJWTSecretLen = 32

func (p *envParser) jwtSecret(cfg *Config) {
	if cfg.JWTSecret == "" {
		if cfg.AppEnv != EnvDevelopment {
			p.errs = append(p.errs, errors.New("JWT_SECRET is required when APP_ENV is not development"))
			return
		}
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			p.errs = append(p.errs, fmt.Errorf("generate development JWT secret: %w", err))
			return
		}
		cfg.JWTSecret = hex.EncodeToString(b) // tokens stop working on restart
		return
	}
	if len(cfg.JWTSecret) < minJWTSecretLen {
		p.errs = append(p.errs, fmt.Errorf("JWT_SECRET must be at least %d characters", minJWTSecretLen))
	}
}

func (p *envParser) intRange(key string, def, lo, hi int) int {
	raw := p.string(key, "")
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		p.errs = append(p.errs, fmt.Errorf("%s=%q must be a number between %d and %d", key, raw, lo, hi))
		return def
	}
	return n
}

func (p *envParser) floatRange(key string, def, lo, hi float64) float64 {
	raw := p.string(key, "")
	if raw == "" {
		return def
	}
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || n < lo || n > hi {
		p.errs = append(p.errs, fmt.Errorf("%s=%q must be a number between %g and %g", key, raw, lo, hi))
		return def
	}
	return n
}

func (p *envParser) duration(key string, def time.Duration) time.Duration {
	raw := p.string(key, "")
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		p.errs = append(p.errs, fmt.Errorf("%s=%q must be a positive duration such as 5s or 1m", key, raw))
		return def
	}
	return d
}

// origins parses a comma-separated list of exact origins. "*" is refused:
// the API takes bearer tokens, so origins must be listed explicitly.
func (p *envParser) origins(key string) []string {
	var out []string
	for _, raw := range p.list(key) {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
			(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			p.errs = append(p.errs, fmt.Errorf("%s: %q is not an origin like https://admin.example.com", key, raw))
			continue
		}
		out = append(out, u.Scheme+"://"+u.Host)
	}
	return out
}

func (p *envParser) list(key string) []string {
	raw := p.string(key, "")
	if raw == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}
