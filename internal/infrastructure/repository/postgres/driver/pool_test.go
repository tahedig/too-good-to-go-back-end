package driver

import (
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestApplyPoolDefaults(t *testing.T) {
	t.Run("sets default max conns when omitted in DATABASE_URL", func(t *testing.T) {
		raw := "postgres://user:pass@localhost:5432/db?sslmode=disable"
		cfg, err := pgxpool.ParseConfig(raw)
		if err != nil {
			t.Fatalf("ParseConfig: %v", err)
		}
		applyPoolDefaults(cfg, raw)
		if cfg.MaxConns < defaultMaxConnsFloor || cfg.MaxConns > defaultMaxConnsCeil {
			t.Fatalf("expected MaxConns in [%d, %d], got %d", defaultMaxConnsFloor, defaultMaxConnsCeil, cfg.MaxConns)
		}
		if cfg.MinConns != defaultMinConns {
			t.Fatalf("expected MinConns %d, got %d", defaultMinConns, cfg.MinConns)
		}
	})

	t.Run("preserves explicit pool_max_conns below floor", func(t *testing.T) {
		raw := "postgres://user:pass@localhost:5432/db?sslmode=disable&pool_max_conns=5"
		cfg, err := pgxpool.ParseConfig(raw)
		if err != nil {
			t.Fatalf("ParseConfig: %v", err)
		}
		applyPoolDefaults(cfg, raw)
		if cfg.MaxConns != 5 {
			t.Fatalf("expected explicit MaxConns=5, got %d", cfg.MaxConns)
		}
		if cfg.MinConns > cfg.MaxConns {
			t.Fatalf("expected MinConns <= MaxConns (%d), got %d", cfg.MaxConns, cfg.MinConns)
		}
	})

	t.Run("preserves explicit pool_max_conns above ceil", func(t *testing.T) {
		raw := "postgres://user:pass@localhost:5432/db?sslmode=disable&pool_max_conns=80"
		cfg, err := pgxpool.ParseConfig(raw)
		if err != nil {
			t.Fatalf("ParseConfig: %v", err)
		}
		applyPoolDefaults(cfg, raw)
		if cfg.MaxConns != 80 {
			t.Fatalf("expected explicit MaxConns=80, got %d", cfg.MaxConns)
		}
	})
}
