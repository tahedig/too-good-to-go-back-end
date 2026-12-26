// Package driver opens the PostgreSQL connection pool shared by the
// Postgres repositories.
package driver

import (
	"context"
	"fmt"
	neturl "net/url"
	"runtime"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
)

const (
	defaultMinConns      = int32(4)
	defaultMaxConnsFloor = int32(16)
	// Conservative per-instance ceiling so multiple replicas fit under
	// PostgreSQL's default max_connections (100). Override via pool_max_conns
	// in DATABASE_URL when the database is sized accordingly.
	defaultMaxConnsCeil      = int32(32)
	defaultMaxConnLifetime   = 30 * time.Minute
	defaultMaxConnIdleTime   = 5 * time.Minute
	defaultHealthCheckPeriod = 1 * time.Minute
)

// NewPool connects to the database described by url
// (postgres://user:pass@host:port/db?sslmode=...) and pings it, so a wrong
// address or password fails at startup instead of on the first login.
func NewPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// pgx redacts the password in parse errors.
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}

	applyPoolDefaults(cfg, url)

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open postgres pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		// Host and database only: the URL may contain a password.
		return nil, fmt.Errorf("connect to postgres at %s:%d/%s: %w",
			cfg.ConnConfig.Host, cfg.ConnConfig.Port, cfg.ConnConfig.Database, err)
	}
	return pool, nil
}

type healthChecker struct {
	pool *pgxpool.Pool
}

// NewHealthChecker reports PostgreSQL in /health.
func NewHealthChecker(pool *pgxpool.Pool) serviceinterface.HealthChecker {
	return &healthChecker{pool: pool}
}

func (h *healthChecker) Name() string { return "postgres" }

func (h *healthChecker) Check(ctx context.Context) error {
	return h.pool.Ping(ctx)
}

func applyPoolDefaults(cfg *pgxpool.Config, rawURL string) {
	if !hasURLQueryParam(rawURL, "pool_max_conns") {
		cfg.MaxConns = min(max(int32(runtime.NumCPU()*4), defaultMaxConnsFloor), defaultMaxConnsCeil)
	}
	if cfg.MinConns <= 0 || cfg.MinConns > cfg.MaxConns {
		cfg.MinConns = min(defaultMinConns, cfg.MaxConns)
	}
	if cfg.MaxConnLifetime <= 0 {
		cfg.MaxConnLifetime = defaultMaxConnLifetime
	}
	if cfg.MaxConnIdleTime <= 0 {
		cfg.MaxConnIdleTime = defaultMaxConnIdleTime
	}
	if cfg.HealthCheckPeriod <= 0 {
		cfg.HealthCheckPeriod = defaultHealthCheckPeriod
	}
}

func hasURLQueryParam(rawURL, key string) bool {
	u, err := neturl.Parse(rawURL)
	if err != nil {
		return false
	}
	return u.Query().Has(key)
}
