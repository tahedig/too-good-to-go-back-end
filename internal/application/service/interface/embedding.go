package serviceinterface

import "context"

// EmbeddingService turns search queries and catalog documents into fixed-dimension
// unit-normalized vectors for pgvector cosine similarity search.
type EmbeddingService interface {
	Enabled() bool
	ModelID() string
	Embed(ctx context.Context, text string) ([]float32, error)
}
