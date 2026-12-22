package recall

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Embedder descriptor helps the derived index isolate vector caches.
type EmbedderDescriptor interface {
	EmbedderIdentity() (provider, model string, dims int)
}

func (e *HashLexical) EmbedderIdentity() (string, string, int) {
	return HashLexicalEmbedder, "v1", e.Dims
}

const (
	EmbedderURLEnv    = "AIOS_MEMO_EMBEDDER_URL"
	EmbedderModelEnv  = "AIOS_MEMO_EMBEDDER_MODEL"
	EmbedderAPIKeyEnv = "AIOS_MEMO_EMBEDDER_API_KEY"
	EmbedderDimsEnv   = "AIOS_MEMO_EMBEDDER_DIMS"
	RerankerEnv       = "AIOS_MEMO_RERANKER"
	RerankerURLEnv    = "AIOS_MEMO_RERANKER_URL"
	RerankerModelEnv  = "AIOS_MEMO_RERANKER_MODEL"
	RerankerAPIKeyEnv = "AIOS_MEMO_RERANKER_API_KEY"
	HTTPAdapterName   = "http"
	LocalHTTPName     = "local-http"
	RerankerHTTPName  = "http"
	RerankerHashName  = "hash-lexical"
)

// HTTPEmbedder calls a local OpenAI-compatible /embeddings endpoint.
type HTTPEmbedder struct {
	BaseURL string
	Model   string
	APIKey  string
	Dims    int
	Client  *http.Client

	dimsMu sync.Mutex
}

func (e *HTTPEmbedder) EmbedderIdentity() (string, string, int) {
	e.dimsMu.Lock()
	defer e.dimsMu.Unlock()
	return HTTPAdapterName, e.Model, e.Dims
}

func (e *HTTPEmbedder) acceptDims(actual int) error {
	e.dimsMu.Lock()
	defer e.dimsMu.Unlock()
	if e.Dims <= 0 {
		e.Dims = actual
		return nil
	}
	if actual != e.Dims {
		return fmt.Errorf("embedding endpoint returned %d dims, want %d", actual, e.Dims)
	}
	return nil
}

func (e *HTTPEmbedder) client() *http.Client {
	if e.Client != nil {
		return e.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (e *HTTPEmbedder) endpoint(path string) string {
	base := strings.TrimRight(strings.TrimSpace(e.BaseURL), "/")
	if strings.HasSuffix(base, "/embeddings") {
		return base
	}
	return base + path
}

func (e *HTTPEmbedder) EmbedText(ctx context.Context, text string) (Vector, error) {
	if strings.TrimSpace(e.BaseURL) == "" {
		return Vector{}, fmt.Errorf("%s requires a URL", EmbedderURLEnv)
	}
	body, err := json.Marshal(map[string]any{"model": e.Model, "input": text})
	if err != nil {
		return Vector{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint("/embeddings"), bytes.NewReader(body))
	if err != nil {
		return Vector{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if e.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+e.APIKey)
	}
	resp, err := e.client().Do(req)
	if err != nil {
		return Vector{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return Vector{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Vector{}, fmt.Errorf("embedding endpoint %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	values, err := decodeEmbedding(raw)
	if err != nil {
		return Vector{}, err
	}
	if err := e.acceptDims(len(values)); err != nil {
		return Vector{}, err
	}
	return Vector{Values: values}, nil
}

func decodeEmbedding(raw []byte) ([]float64, error) {
	var payload struct {
		Data []struct {
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
		Embedding []float64 `json:"embedding"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	if len(payload.Data) > 0 && len(payload.Data[0].Embedding) > 0 {
		return payload.Data[0].Embedding, nil
	}
	if len(payload.Embedding) > 0 {
		return payload.Embedding, nil
	}
	return nil, fmt.Errorf("embedding response contained no vector")
}

// ResolveEmbedderWithEnv resolves hash-lexical (default opt-in) or a local
// OpenAI-compatible HTTP adapter. It never performs network calls during setup.
func ResolveEmbedderWithEnv(raw, icuDirectory string, lookup func(string) string) (Embedder, error) {
	if lookup == nil {
		lookup = os.Getenv
	}
	value := rootLower(trim(raw))
	switch value {
	case "", "off", "none":
		return nil, nil
	case HashLexicalEmbedder:
		return NewHashLexical(256, icuDirectory), nil
	case HTTPAdapterName, LocalHTTPName, "openai-compatible", "openai":
		url := strings.TrimSpace(lookup(EmbedderURLEnv))
		if url == "" {
			return nil, fmt.Errorf("%s requires %s", EmbedderEnv, EmbedderURLEnv)
		}
		dims := 0
		if parsed, err := strconv.Atoi(strings.TrimSpace(lookup(EmbedderDimsEnv))); err == nil && parsed > 0 {
			dims = parsed
		}
		return &HTTPEmbedder{
			BaseURL: url,
			Model:   strings.TrimSpace(lookup(EmbedderModelEnv)),
			APIKey:  strings.TrimSpace(lookup(EmbedderAPIKeyEnv)),
			Dims:    dims,
		}, nil
	}
	return nil, fmt.Errorf("%s must be \"%s\", \"%s\" or unset (got \"%s\")", EmbedderEnv, HashLexicalEmbedder, HTTPAdapterName, value)
}

// Reranker reorders candidate documents for a query.
type Reranker interface {
	Rerank(ctx context.Context, query string, documents []string) ([]float64, error)
}

// HashLexicalReranker is a deterministic local fallback based on lexical overlap.
type HashLexicalReranker struct{}

func (HashLexicalReranker) Rerank(ctx context.Context, query string, documents []string) ([]float64, error) {
	tokens := FeedbackTokens(query)
	scores := make([]float64, len(documents))
	for i, document := range documents {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		lower := strings.ToLower(document)
		hits := 0
		for _, token := range tokens {
			if strings.Contains(lower, token) {
				hits++
			}
		}
		if len(tokens) > 0 {
			scores[i] = float64(hits) / float64(len(tokens))
		}
	}
	return scores, nil
}

// HTTPReranker calls a local OpenAI-compatible /rerank endpoint.
type HTTPReranker struct {
	BaseURL string
	Model   string
	APIKey  string
	Client  *http.Client
}

func (r *HTTPReranker) client() *http.Client {
	if r.Client != nil {
		return r.Client
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (r *HTTPReranker) endpoint() string {
	base := strings.TrimRight(strings.TrimSpace(r.BaseURL), "/")
	if strings.HasSuffix(base, "/rerank") {
		return base
	}
	return base + "/rerank"
}

func (r *HTTPReranker) Rerank(ctx context.Context, query string, documents []string) ([]float64, error) {
	if strings.TrimSpace(r.BaseURL) == "" {
		return nil, fmt.Errorf("%s requires a URL", RerankerURLEnv)
	}
	body, err := json.Marshal(map[string]any{"model": r.Model, "query": query, "documents": documents})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+r.APIKey)
	}
	resp, err := r.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("rerank endpoint %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return decodeRerank(raw, len(documents))
}

func decodeRerank(raw []byte, count int) ([]float64, error) {
	var payload struct {
		Results []struct {
			Index          *int     `json:"index"`
			RelevanceScore *float64 `json:"relevance_score"`
			Score          *float64 `json:"score"`
		} `json:"results"`
		Data []struct {
			Index          *int     `json:"index"`
			RelevanceScore *float64 `json:"relevance_score"`
			Score          *float64 `json:"score"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	entries := payload.Results
	if len(entries) == 0 {
		entries = payload.Data
	}
	scores := make([]float64, count)
	for position, entry := range entries {
		index := position
		if entry.Index != nil {
			index = *entry.Index
		}
		if index < 0 || index >= count {
			continue
		}
		switch {
		case entry.RelevanceScore != nil:
			scores[index] = *entry.RelevanceScore
		case entry.Score != nil:
			scores[index] = *entry.Score
		}
	}
	if len(entries) == 0 && count > 0 {
		return nil, fmt.Errorf("rerank response contained no scores")
	}
	return scores, nil
}

// ResolveRerankerWithEnv resolves the explicit reranker adapter using the
// supplied environment lookup. It never performs network calls during setup.
func ResolveRerankerWithEnv(raw string, lookup func(string) string) (Reranker, error) {
	if lookup == nil {
		lookup = os.Getenv
	}
	value := rootLower(trim(raw))
	switch value {
	case "", "off", "none":
		return nil, nil
	case RerankerHashName:
		return HashLexicalReranker{}, nil
	case RerankerHTTPName, LocalHTTPName, "openai-compatible", "openai":
		url := strings.TrimSpace(lookup(RerankerURLEnv))
		if url == "" {
			return nil, fmt.Errorf("%s requires %s", RerankerEnv, RerankerURLEnv)
		}
		return &HTTPReranker{
			BaseURL: url,
			Model:   strings.TrimSpace(lookup(RerankerModelEnv)),
			APIKey:  strings.TrimSpace(lookup(RerankerAPIKeyEnv)),
		}, nil
	}
	return nil, fmt.Errorf("%s must be \"%s\", \"%s\" or unset (got \"%s\")", RerankerEnv, RerankerHashName, RerankerHTTPName, value)
}

// ResolveReranker resolves the explicit reranker adapter; off by default.
func ResolveReranker(raw string) (Reranker, error) {
	return ResolveRerankerWithEnv(raw, os.Getenv)
}

func contentDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
