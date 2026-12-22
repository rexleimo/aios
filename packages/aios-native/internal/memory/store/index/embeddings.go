package index

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// EmbeddingCacheKey isolates cached vectors by provider, model and dimension.
func EmbeddingCacheKey(provider, model string, dims int) string {
	return provider + "|" + model + "|" + fmt.Sprint(dims)
}

// GetEmbedding returns a cached vector for one cache key and content digest.
func (i *Index) GetEmbedding(ctx context.Context, cacheKey, contentHash string) ([]float64, bool, error) {
	var raw string
	err := i.db.QueryRowContext(ctx, `SELECT vector FROM embeddings WHERE cache_key = ? AND content_hash = ?`, cacheKey, contentHash).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	values := []float64{}
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil, false, err
	}
	return values, true, nil
}

// PutEmbedding stores a vector under its provider/model/dims cache key.
func (i *Index) PutEmbedding(ctx context.Context, cacheKey, provider, model string, dims int, contentHash string, vector []float64) error {
	encoded, err := json.Marshal(vector)
	if err != nil {
		return err
	}
	_, err = i.db.ExecContext(ctx, `INSERT INTO embeddings(cache_key, content_hash, provider, model, dims, vector)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(cache_key, content_hash) DO UPDATE SET vector = excluded.vector`,
		cacheKey, contentHash, provider, model, dims, string(encoded))
	return err
}
