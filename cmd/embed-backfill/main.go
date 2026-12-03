package main

import (
	"context"
	"flag"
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
	batchSize := flag.Int("batch-size", 100, "number of records to fetch and embed per batch")
	force := flag.Bool("force", false, "rebuild embeddings for all records, even if already populated for the current model")
	flag.Parse()

	if *batchSize <= 0 {
		slog.Error("batch-size must be positive")
		os.Exit(1)
	}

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

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	pool, err := driver.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("connect db", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	modelID := embedder.ModelID()
	slog.Info("starting embedding backfill", "model", modelID, "batch_size", *batchSize, "force", *force)

	offerCount, err := backfillOffers(ctx, pool, embedder, modelID, *batchSize, *force)
	if err != nil {
		slog.Error("backfill offers", "error", err)
		os.Exit(1)
	}
	storeCount, err := backfillStores(ctx, pool, embedder, modelID, *batchSize, *force)
	if err != nil {
		slog.Error("backfill stores", "error", err)
		os.Exit(1)
	}
	slog.Info("embedding backfill completed", "model", modelID, "offers", offerCount, "stores", storeCount)
}

type embedRecord struct {
	id   int64
	text string
}

func backfillOffers(
	ctx context.Context,
	pool *pgxpool.Pool,
	embedder serviceinterface.EmbeddingService,
	modelID string,
	batchSize int,
	force bool,
) (int, error) {
	return runBatchedBackfill(ctx, "offers", batchSize, func(lastID int64) ([]embedRecord, error) {
		rows, err := pool.Query(ctx, `
			SELECT o.id, o.title, COALESCE(o.description, ''), COALESCE(c.name_fa, ''), s.name
			FROM offers o
			JOIN stores s ON s.id = o.store_id
			LEFT JOIN categories c ON c.id = COALESCE(o.category_id, s.category_id)
			WHERE o.deleted_at IS NULL
			  AND o.id > $1
			  AND ($2::boolean OR o.embedding IS NULL OR o.embedding_model IS DISTINCT FROM $3)
			ORDER BY o.id
			LIMIT $4`, lastID, force, modelID, batchSize)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var batch []embedRecord
		for rows.Next() {
			var id int64
			var title, desc, cat, store string
			if err := rows.Scan(&id, &title, &desc, &cat, &store); err != nil {
				return nil, err
			}
			batch = append(batch, embedRecord{
				id:   id,
				text: strings.Join([]string{title, desc, cat, store}, " "),
			})
		}
		return batch, rows.Err()
	}, func(rec embedRecord) error {
		vec, err := embedder.Embed(ctx, rec.text)
		if err != nil {
			return fmt.Errorf("embed offer %d: %w", rec.id, err)
		}
		_, err = pool.Exec(ctx,
			`UPDATE offers SET embedding = $1::vector, embedding_model = $2 WHERE id = $3`,
			embedding.FormatVectorLiteral(vec), modelID, rec.id,
		)
		return err
	})
}

func backfillStores(
	ctx context.Context,
	pool *pgxpool.Pool,
	embedder serviceinterface.EmbeddingService,
	modelID string,
	batchSize int,
	force bool,
) (int, error) {
	return runBatchedBackfill(ctx, "stores", batchSize, func(lastID int64) ([]embedRecord, error) {
		rows, err := pool.Query(ctx, `
			SELECT s.id, s.name, COALESCE(s.description, ''), COALESCE(c.name_fa, ''), s.city, s.address_line
			FROM stores s
			LEFT JOIN categories c ON c.id = s.category_id
			WHERE s.deleted_at IS NULL
			  AND s.id > $1
			  AND ($2::boolean OR s.embedding IS NULL OR s.embedding_model IS DISTINCT FROM $3)
			ORDER BY s.id
			LIMIT $4`, lastID, force, modelID, batchSize)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		var batch []embedRecord
		for rows.Next() {
			var id int64
			var name, desc, cat, city, addr string
			if err := rows.Scan(&id, &name, &desc, &cat, &city, &addr); err != nil {
				return nil, err
			}
			batch = append(batch, embedRecord{
				id:   id,
				text: strings.Join([]string{name, desc, cat, city, addr}, " "),
			})
		}
		return batch, rows.Err()
	}, func(rec embedRecord) error {
		vec, err := embedder.Embed(ctx, rec.text)
		if err != nil {
			return fmt.Errorf("embed store %d: %w", rec.id, err)
		}
		_, err = pool.Exec(ctx,
			`UPDATE stores SET embedding = $1::vector, embedding_model = $2 WHERE id = $3`,
			embedding.FormatVectorLiteral(vec), modelID, rec.id,
		)
		return err
	})
}

func runBatchedBackfill(
	ctx context.Context,
	entity string,
	batchSize int,
	fetchBatch func(lastID int64) ([]embedRecord, error),
	processOne func(rec embedRecord) error,
) (int, error) {
	started := time.Now()
	var (
		lastID int64
		total  int
		batchN int
	)
	for {
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
		batch, err := fetchBatch(lastID)
		if err != nil {
			return total, err
		}
		if len(batch) == 0 {
			return total, nil
		}
		batchN++
		for _, rec := range batch {
			if err := processOne(rec); err != nil {
				return total, err
			}
			lastID = rec.id
			total++
		}
		slog.Info("backfill batch progress",
			"entity", entity,
			"batch", batchN,
			"batch_size", len(batch),
			"total_updated", total,
			"last_id", lastID,
			"elapsed", time.Since(started).Round(time.Millisecond).String(),
		)
		if len(batch) < batchSize {
			return total, nil
		}
	}
}
