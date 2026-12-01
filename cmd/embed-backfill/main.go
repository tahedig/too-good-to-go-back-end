package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/embedding"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/postgres/driver"
)

func main() {
	cfg, err := bootstrap.LoadConfig()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}
	if cfg.DatabaseURL == "" {
		slog.Error("DATABASE_URL is required")
		os.Exit(1)
	}

	embedder := embedding.NewClient(cfg, nil)
	if !embedder.Enabled() {
		slog.Error("embedding provider is disabled; set EMBEDDING_PROVIDER (openai|gemini|ollama) and API key if required")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	pool, err := driver.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("connect db", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	offerCount, err := backfillOffers(ctx, pool, embedder)
	if err != nil {
		slog.Error("backfill offers", "error", err)
		os.Exit(1)
	}
	storeCount, err := backfillStores(ctx, pool, embedder)
	if err != nil {
		slog.Error("backfill stores", "error", err)
		os.Exit(1)
	}
	slog.Info("embedding backfill completed", "offers", offerCount, "stores", storeCount)
}

func backfillOffers(ctx context.Context, pool *pgxpool.Pool, embedder serviceinterface.EmbeddingService) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT o.id, o.title, COALESCE(o.description, ''), COALESCE(c.name_fa, ''), s.name
		FROM offers o
		JOIN stores s ON s.id = o.store_id
		LEFT JOIN categories c ON c.id = COALESCE(o.category_id, s.category_id)
		WHERE o.deleted_at IS NULL AND o.embedding IS NULL
		ORDER BY o.id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type item struct {
		id   int64
		text string
	}
	var items []item
	for rows.Next() {
		var id int64
		var title, desc, cat, store string
		if err := rows.Scan(&id, &title, &desc, &cat, &store); err != nil {
			return 0, err
		}
		items = append(items, item{
			id:   id,
			text: strings.Join([]string{title, desc, cat, store}, " "),
		})
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, it := range items {
		vec, err := embedder.Embed(ctx, it.text)
		if err != nil {
			return 0, fmt.Errorf("embed offer %d: %w", it.id, err)
		}
		if _, err := pool.Exec(ctx, `UPDATE offers SET embedding = $1::vector WHERE id = $2`,
			embedding.FormatVectorLiteral(vec), it.id); err != nil {
			return 0, fmt.Errorf("update offer %d: %w", it.id, err)
		}
	}
	return len(items), nil
}

func backfillStores(ctx context.Context, pool *pgxpool.Pool, embedder serviceinterface.EmbeddingService) (int, error) {
	rows, err := pool.Query(ctx, `
		SELECT s.id, s.name, COALESCE(s.description, ''), COALESCE(c.name_fa, ''), s.city, s.address_line
		FROM stores s
		LEFT JOIN categories c ON c.id = s.category_id
		WHERE s.deleted_at IS NULL AND s.embedding IS NULL
		ORDER BY s.id`)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	type item struct {
		id   int64
		text string
	}
	var items []item
	for rows.Next() {
		var id int64
		var name, desc, cat, city, addr string
		if err := rows.Scan(&id, &name, &desc, &cat, &city, &addr); err != nil {
			return 0, err
		}
		items = append(items, item{
			id:   id,
			text: strings.Join([]string{name, desc, cat, city, addr}, " "),
		})
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, it := range items {
		vec, err := embedder.Embed(ctx, it.text)
		if err != nil {
			return 0, fmt.Errorf("embed store %d: %w", it.id, err)
		}
		if _, err := pool.Exec(ctx, `UPDATE stores SET embedding = $1::vector WHERE id = $2`,
			embedding.FormatVectorLiteral(vec), it.id); err != nil {
			return 0, fmt.Errorf("update store %d: %w", it.id, err)
		}
	}
	return len(items), nil
}
