package recall

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestResolveEmbedderDefaultsAndEnv(t *testing.T) {
	empty := func(string) string { return "" }
	if got, err := ResolveEmbedderWithEnv("", "", empty); err != nil || got != nil {
		t.Fatalf("unset embedder should be off: %v %v", got, err)
	}
	hash, err := ResolveEmbedderWithEnv("", "", empty)
	if err != nil || hash != nil {
		t.Fatalf("default setup must not call network: %v %v", hash, err)
	}
	hash, err = ResolveEmbedder("hash-lexical", "")
	if err != nil || hash == nil {
		t.Fatalf("hash-lexical unavailable: %v %v", hash, err)
	}
	if provider, model, dims := hash.(EmbedderDescriptor).EmbedderIdentity(); provider != HashLexicalEmbedder || model == "" || dims != 256 {
		t.Fatalf("unexpected hash identity: %s %s %d", provider, model, dims)
	}
	values := map[string]string{EmbedderURLEnv: "http://127.0.0.1:9", EmbedderModelEnv: "local-model", EmbedderDimsEnv: "3"}
	lookup := func(key string) string { return values[key] }
	adapter, err := ResolveEmbedderWithEnv("http", "", lookup)
	if err != nil {
		t.Fatal(err)
	}
	httpEmbedder, ok := adapter.(*HTTPEmbedder)
	if !ok || httpEmbedder.BaseURL != values[EmbedderURLEnv] || httpEmbedder.Model != "local-model" || httpEmbedder.Dims != 3 {
		t.Fatalf("unexpected http embedder: %+v", adapter)
	}
	if _, err := ResolveEmbedderWithEnv("http", "", empty); err == nil {
		t.Fatal("http without URL must fail")
	}
	if _, err := ResolveEmbedderWithEnv("remote-cloud", "", empty); err == nil {
		t.Fatal("unknown embedder must fail")
	}
}

func TestHTTPEmbedderAndRerankerLocalAdapters(t *testing.T) {
	var embedCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/embeddings":
			embedCalls.Add(1)
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["input"] != "hello world" || body["model"] != "local-model" {
				http.Error(w, "bad body", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"embedding":[0.5,0.5]}]}`))
		case "/rerank":
			_, _ = w.Write([]byte(`{"results":[{"index":1,"relevance_score":0.9},{"index":0,"relevance_score":0.2}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	embedder := &HTTPEmbedder{BaseURL: server.URL, Model: "local-model", APIKey: "test-key", Dims: 2}
	vector, err := embedder.EmbedText(context.Background(), "hello world")
	if err != nil || len(vector.Values) != 2 || math.Abs(vector.Values[0]-0.5) > 1e-9 || embedCalls.Load() != 1 {
		t.Fatalf("embed failed: %+v %v calls=%d", vector, err, embedCalls.Load())
	}
	reranker := &HTTPReranker{BaseURL: server.URL, Model: "local-model", APIKey: "test-key"}
	scores, err := reranker.Rerank(context.Background(), "q", []string{"a", "b"})
	if err != nil || len(scores) != 2 || scores[1] != 0.9 || scores[0] != 0.2 {
		t.Fatalf("rerank failed: %v %v", scores, err)
	}
}

func TestHTTPEmbedderLearnedDimsUseStableCacheKey(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"data":[{"embedding":[0.25,0.75]}]}`))
	}))
	defer server.Close()
	s := recallFixture(t)
	ctx := context.Background()
	x := &searcher{ctx: ctx, s: s}
	first := &HTTPEmbedder{BaseURL: server.URL, Model: "local-model"}
	if _, err := x.embedCached(ctx, first, "learn dims"); err != nil {
		t.Fatal(err)
	}
	if _, _, dims := first.EmbedderIdentity(); dims != 2 {
		t.Fatalf("learned dims = %d, want 2", dims)
	}
	second := &HTTPEmbedder{BaseURL: server.URL, Model: "local-model", Dims: 2}
	vector, err := x.embedCached(ctx, second, "learn dims")
	if err != nil || len(vector.Values) != 2 || calls.Load() != 1 {
		t.Fatalf("cache lookup after learned dims failed: len=%d calls=%d err=%v", len(vector.Values), calls.Load(), err)
	}
	x.closeIndex()
}

func TestEmbeddingCacheIsolatedByProviderModelDims(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	x := &searcher{ctx: ctx, s: s}
	for i, identity := range [][3]any{
		{"hash-lexical", "v1", 2},
		{"hash-lexical", "v2", 2},
		{"http", "v1", 2},
		{"hash-lexical", "v1", 3},
		{"hash-lexical", "v1", 2},
	} {
		provider, model, dims := identity[0].(string), identity[1].(string), identity[2].(int)
		embedder := &countingEmbedder{provider: provider, model: model, dims: dims}
		vector, err := x.embedCached(ctx, embedder, "same content")
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		if len(vector.Values) != dims {
			t.Fatalf("case %d dims: %d != %d", i, len(vector.Values), dims)
		}
		wantCalls := int32(1)
		if i == 4 {
			wantCalls = 1 // exact identity hit reuses cached vector for this instance
		}
		if i == 4 && embedder.calls.Load() != 0 {
			t.Fatalf("exact identity should hit cache, calls=%d", embedder.calls.Load())
		}
		if i != 4 && embedder.calls.Load() != wantCalls {
			t.Fatalf("case %d expected fresh call, calls=%d", i, embedder.calls.Load())
		}
	}
	x.closeIndex()
}

type countingEmbedder struct {
	provider, model string
	dims            int
	calls           atomic.Int32
}

func (e *countingEmbedder) EmbedderIdentity() (string, string, int) {
	return e.provider, e.model, e.dims
}
func (e *countingEmbedder) EmbedText(ctx context.Context, text string) (Vector, error) {
	e.calls.Add(1)
	values := make([]float64, e.dims)
	for i := range values {
		values[i] = 1 / float64(e.dims+1)
	}
	return Vector{Values: values}, nil
}
