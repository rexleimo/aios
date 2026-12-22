package parity

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	memindex "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/index"
)

var SearchMemoSelected = recall.SearchMemoSelected
var ListMemoEvents = recall.ListMemoEvents
var RecordFeedback = recall.RecordFeedback
var ReadFeedbackScores = recall.ReadFeedbackScores
var FeedbackPath = recall.FeedbackPath
var FeedbackTokens = recall.FeedbackTokens
var FeedbackQueryHash = recall.FeedbackQueryHash
var ResolveEmbedderWithEnv = recall.ResolveEmbedderWithEnv
var ResolveEmbedder = recall.ResolveEmbedder
var ResolveRerankerWithEnv = recall.ResolveRerankerWithEnv

type MemoQuery = recall.MemoQuery
type FeedbackQuery = recall.FeedbackQuery
type FeedbackInput = recall.FeedbackInput
type Embedder = recall.Embedder
type EmbedderDescriptor = recall.EmbedderDescriptor
type Vector = recall.Vector
type HTTPEmbedder = recall.HTTPEmbedder
type HTTPReranker = recall.HTTPReranker

const (
	HashLexicalEmbedder = recall.HashLexicalEmbedder
	EmbedderURLEnv      = recall.EmbedderURLEnv
	EmbedderModelEnv    = recall.EmbedderModelEnv
	EmbedderAPIKeyEnv   = recall.EmbedderAPIKeyEnv
	EmbedderDimsEnv     = recall.EmbedderDimsEnv
	RerankerEnv         = recall.RerankerEnv
	RerankerURLEnv      = recall.RerankerURLEnv
	RerankerModelEnv    = recall.RerankerModelEnv
	RerankerAPIKeyEnv   = recall.RerankerAPIKeyEnv
)

func TestDerivedIndexRebuildAfterDeleteAndCorruption(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	if _, err := s.Append(ctx, map[string]any{"storage": "file", "text": "项目记忆 alpha deployment pipeline"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, map[string]any{"storage": "file", "text": "项目记忆 beta release checklist"}); err != nil {
		t.Fatal(err)
	}
	query := func() []string {
		rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "alpha deployment", Limit: 5, Space: "default"}})
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, row := range rows {
			out = append(out, str(row["eventId"]))
		}
		return out
	}
	before := query()
	if len(before) != 1 {
		t.Fatalf("expected one match, got %v", before)
	}
	indexPath := filepath.Join(s.MemoRoot, ".derived", "index.sqlite")
	if _, err := os.Stat(indexPath); err != nil {
		t.Fatalf("derived index not created at %s: %v", indexPath, err)
	}
	if err := os.Remove(indexPath); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(indexPath + "-wal")
	_ = os.Remove(indexPath + "-shm")
	afterDelete := query()
	if len(afterDelete) != len(before) || afterDelete[0] != before[0] {
		t.Fatalf("delete rebuild drift: before=%v after=%v", before, afterDelete)
	}
	if err := os.WriteFile(indexPath, []byte("not a sqlite database"), 0644); err != nil {
		t.Fatal(err)
	}
	afterCorrupt := query()
	if len(afterCorrupt) != len(before) || afterCorrupt[0] != before[0] {
		t.Fatalf("corruption rebuild drift: before=%v after=%v", before, afterCorrupt)
	}
}

func TestDerivedIndexTracksAccessAndCJKCoverage(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	row, err := s.Append(ctx, map[string]any{"storage": "file", "text": "部署流程与发布检查清单"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "部署流程", Limit: 3, Space: "default"}}); err != nil {
		t.Fatal(err)
	}
	idx, err := memindex.Open(s.MemoRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	ids, err := idx.SearchIDs(ctx, "发布检查", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != str(row["eventId"]) {
		t.Fatalf("CJK bigram search mismatch: %v", ids)
	}
	stats, err := idx.AccessStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats[str(row["eventId"])].Count < 1 {
		t.Fatalf("access_count not recorded: %+v", stats)
	}
}

func TestDerivedSearchExcludesSupersededBeforeCandidateLimit(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	old, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": "alpha launch checklist obsolete"})
	if err != nil {
		t.Fatal(err)
	}
	oldID := str(old["eventId"])
	if _, err := s.Append(ctx, map[string]any{
		"storage": "file", "space": "default", "text": "beta replacement note without query words",
		"supersedes": []string{oldID},
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 90; i++ {
		if _, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": fmt.Sprintf("unrelated filler note %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "alpha launch", Limit: 10, Space: "default"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if str(row["eventId"]) == oldID {
			t.Fatalf("superseded event revived: %v", row)
		}
	}
}

func TestDerivedSearchFiltersSpaceBeforeCandidateLimit(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	for i := 0; i < 80; i++ {
		if _, err := s.Append(ctx, map[string]any{
			"storage": "file", "space": "default",
			"text": fmt.Sprintf("sharedneedle sharedneedle sharedneedle sharedneedle filler %d", i),
		}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := s.Append(ctx, map[string]any{"storage": "file", "space": "alt", "text": fmt.Sprintf("sharedneedle alt note %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "sharedneedle", Limit: 10, Space: "alt"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("alt space starved: got %d rows", len(rows))
	}
	for _, row := range rows {
		if str(row["spaceKey"]) != "alt" {
			t.Fatalf("non-alt row leaked: %v", row)
		}
	}
}

func recallFixture(t *testing.T) *store.Store {
	t.Helper()
	root := t.TempDir()
	s, err := store.Open(store.Config{
		Workspace:    root,
		Env:          map[string]string{"AIOS_HOME": filepath.Join(root, "home")},
		LockTimeout:  300 * time.Millisecond,
		PollInterval: time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestFeedbackLegacyRowsRemainCompatible(t *testing.T) {
	s := recallFixture(t)
	ledger := FeedbackPath(s)
	if err := os.MkdirAll(filepath.Dir(ledger), 0755); err != nil {
		t.Fatal(err)
	}
	legacy := `{"schemaVersion":1,"kind":"aios.memory-recall-feedback","at":"2026-01-01T00:00:00.000Z","signal":"useful","eventId":"evt-1"}` + "\n" +
		`{"schemaVersion":1,"kind":"aios.memory-recall-feedback","at":"2026-01-01T00:00:01.000Z","signal":"useful","eventId":"evt-1"}` + "\n" +
		`{"schemaVersion":1,"kind":"aios.memory-recall-feedback","at":"2026-01-01T00:00:02.000Z","signal":"useful","event_id":"evt-snake"}` + "\n"
	if err := os.WriteFile(ledger, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	scores := ReadFeedbackScores(context.Background(), s)
	if got := scores.ApplyScore(1, "evt-1", FeedbackQuery{Query: "totally unrelated words"}); math.Abs(got-4) > 1e-9 {
		t.Fatalf("legacy useful boost mismatch: %v", got)
	}
	if got := scores.ApplyScore(1, "evt-snake", FeedbackQuery{Query: "totally unrelated words"}); math.Abs(got-2.5) > 1e-9 {
		t.Fatalf("snake_case event_id boost mismatch: %v", got)
	}
}

func TestFeedbackQueryScopeDedupAndSessionCap(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	for i := 0; i < 6; i++ {
		result := RecordFeedback(ctx, s, FeedbackInput{
			EventIDs:  []string{"hot"},
			Query:     "project alpha deploy",
			SessionID: "s" + string(rune('a'+i)),
			Signal:    "useful",
		})
		if result.Status != "recorded" {
			t.Fatalf("record failed: %+v", result)
		}
	}
	// Duplicate signals in one session must count once.
	for i := 0; i < 3; i++ {
		RecordFeedback(ctx, s, FeedbackInput{EventIDs: []string{"dedup"}, Query: "project alpha deploy", SessionID: "same", Signal: "useful"})
	}
	for i := 0; i < 5; i++ {
		RecordFeedback(ctx, s, FeedbackInput{EventIDs: []string{"stale"}, Query: "project alpha deploy", SessionID: "imp" + string(rune('a'+i)), Signal: "impression"})
	}
	scores := ReadFeedbackScores(ctx, s)
	related := FeedbackQuery{Query: "project alpha deploy", Tokens: FeedbackTokens("project alpha deploy")}
	if got := scores.ApplyScore(0, "hot", related); math.Abs(got-4.5) > 1e-9 {
		t.Fatalf("cap=4 should clamp useful boost to 4.5, got %v", got)
	}
	if got := scores.ApplyScore(0, "dedup", related); math.Abs(got-1.5) > 1e-9 {
		t.Fatalf("same-session useful must count once, got %v", got)
	}
	unrelated := FeedbackQuery{Query: "gardening tomatoes", Tokens: FeedbackTokens("gardening tomatoes")}
	if got := scores.ApplyScore(1, "hot", unrelated); got != 1 {
		t.Fatalf("unrelated query must not inherit boost: %v", got)
	}
	partial := FeedbackQuery{Query: "alpha only", Tokens: FeedbackTokens("alpha only")}
	if got := scores.ApplyScore(1, "dedup", partial); got <= 1 || got >= 2.5 {
		t.Fatalf("similarity should scale boost, got %v", got)
	}
	if got := scores.ApplyScore(1, "stale", related); math.Abs(got-0.6) > 1e-9 {
		t.Fatalf("5 matching impression sessions without useful should decay: %v", got)
	}
	if got := scores.ApplyScore(1, "stale", unrelated); got != 1 {
		t.Fatalf("impression decay leaked across queries: %v", got)
	}
}

func TestFeedbackRecordWritesQueryHashAndTokens(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	result := RecordFeedback(ctx, s, FeedbackInput{EventIDs: []string{"e1"}, Query: "  记住 部署 流程  ", SessionID: "sess", Signal: "useful"})
	if result.Status != "recorded" || result.Recorded != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	scores := ReadFeedbackScores(ctx, s)
	if entry := scores.Get("e1"); entry.Useful != 1 {
		t.Fatalf("feedback score not recorded: %+v", entry)
	}
	raw, err := os.ReadFile(FeedbackPath(s))
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &row); err != nil {
		t.Fatal(err)
	}
	tokens, _ := row["queryTokens"].([]any)
	if row["queryHash"] != FeedbackQueryHash("记住 部署 流程") || len(tokens) == 0 || row["sessionId"] != "sess" {
		t.Fatalf("query hash/tokens/session not recorded: %+v", row)
	}
}

// TestMemoSearchTenThousandLatency is an opt-in scale gate: run with
// AIOS_SCALE_TEST=1 go test ./internal/memory/parity/recall -run TestMemoSearchTenThousandLatency -v
func TestMemoSearchTenThousandLatency(t *testing.T) {
	if os.Getenv("AIOS_SCALE_TEST") == "" {
		t.Skip("set AIOS_SCALE_TEST=1 to run the 10k memo latency gate")
	}
	root := t.TempDir()
	s, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_HOME": filepath.Join(root, "home")}})
	if err != nil {
		t.Fatal(err)
	}
	eventsPath := s.FileEventsPath()
	if err := os.MkdirAll(filepath.Dir(eventsPath), 0755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(eventsPath)
	if err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 10000; i++ {
		text := fmt.Sprintf("project memory note %d about release checklist and deployment", i)
		if i%10 == 0 {
			text += " alpha pipeline rollout"
		}
		ts := base.Add(time.Duration(i) * time.Second).Format("2006-01-02T15:04:05.000Z")
		row := map[string]any{
			"schemaVersion": 1,
			"eventId":       fmt.Sprintf("memo:default:scale-%06d", i),
			"storage":       "file",
			"space":         "default",
			"spaceKey":      "default",
			"ts":            ts,
			"role":          "user",
			"kind":          "memo",
			"text":          text,
			"refs":          []string{},
			"scope":         "project_shared",
			"agent":         "",
			"claimStatus":   "stored",
			"trustClass":    "model_generated",
			"provenance":    map[string]any{},
			"validAt":       ts,
			"seq":           i + 1,
		}
		encoded, _ := json.Marshal(row)
		if _, err := file.Write(append(encoded, '\n')); err != nil {
			t.Fatal(err)
		}
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	startBuild := time.Now()
	if _, err := ListMemoEvents(ctx, s, "file", Options{Space: "default", Limit: 1}); err != nil {
		t.Fatal(err)
	}
	buildMs := float64(time.Since(startBuild).Microseconds()) / 1000
	latencies := make([]float64, 0, 30)
	for i := 0; i < 30; i++ {
		started := time.Now()
		rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "project alpha deployment", Limit: 5, Space: "default"}})
		if err != nil {
			t.Fatal(err)
		}
		latencies = append(latencies, float64(time.Since(started).Microseconds())/1000)
		if len(rows) == 0 {
			t.Fatal("expected matches")
		}
	}
	sort.Float64s(latencies)
	index := int(math.Ceil(0.95*float64(len(latencies)))) - 1
	p95 := latencies[index]
	t.Logf("10k warm build=%.2fms p95=%.2fms mean=%.2fms", buildMs, p95, average(latencies))
	if p95 >= 50 {
		t.Fatalf("p95 %.2fms exceeds 50ms gate", p95)
	}
}

func average(values []float64) float64 {
	total := 0.0
	for _, value := range values {
		total += value
	}
	return total / float64(len(values))
}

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
	if _, err := s.Append(ctx, map[string]any{"storage": "file", "text": "learn dims"}); err != nil {
		t.Fatal(err)
	}
	first := &HTTPEmbedder{BaseURL: server.URL, Model: "local-model"}
	if _, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "learn dims", Limit: 5, Space: "default"}, Embedder: first}); err != nil {
		t.Fatal(err)
	}
	if _, _, dims := first.EmbedderIdentity(); dims != 2 {
		t.Fatalf("learned dims = %d, want 2", dims)
	}
	if calls.Load() != 1 {
		t.Fatalf("first search calls = %d, want 1", calls.Load())
	}
	second := &HTTPEmbedder{BaseURL: server.URL, Model: "local-model", Dims: 2}
	if _, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "learn dims", Limit: 5, Space: "default"}, Embedder: second}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("cache lookup after learned dims missed: calls=%d", calls.Load())
	}
}

func TestEmbeddingCacheIsolatedByProviderModelDims(t *testing.T) {
	s := recallFixture(t)
	ctx := context.Background()
	if _, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": "same content"}); err != nil {
		t.Fatal(err)
	}
	for i, identity := range [][3]any{
		{"hash-lexical", "v1", 2},
		{"hash-lexical", "v2", 2},
		{"http", "v1", 2},
		{"hash-lexical", "v1", 3},
		{"hash-lexical", "v1", 2},
	} {
		provider, model, dims := identity[0].(string), identity[1].(string), identity[2].(int)
		embedder := &countingEmbedder{provider: provider, model: model, dims: dims}
		if _, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "same content", Limit: 5, Space: "default"}, Embedder: embedder}); err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		wantCalls := int32(1)
		if i == 4 {
			wantCalls = 0
		}
		if embedder.calls.Load() != wantCalls {
			t.Fatalf("case %d expected %d calls, got %d", i, wantCalls, embedder.calls.Load())
		}
	}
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

func TestResolveRerankerDefaultOffAndEnvValidation(t *testing.T) {
	empty := func(string) string { return "" }
	if got, err := ResolveRerankerWithEnv("", empty); err != nil || got != nil {
		t.Fatalf("unset reranker must be off: %v %v", got, err)
	}
	if got, err := ResolveRerankerWithEnv("off", empty); err != nil || got != nil {
		t.Fatalf("off reranker must be nil: %v %v", got, err)
	}
	values := map[string]string{RerankerURLEnv: "http://127.0.0.1:9", RerankerModelEnv: "local-rerank", RerankerAPIKeyEnv: "secret"}
	lookup := func(key string) string { return values[key] }
	adapter, err := ResolveRerankerWithEnv("http", lookup)
	if err != nil {
		t.Fatal(err)
	}
	httpReranker, ok := adapter.(*HTTPReranker)
	if !ok || httpReranker.BaseURL != values[RerankerURLEnv] || httpReranker.Model != "local-rerank" || httpReranker.APIKey != "secret" {
		t.Fatalf("unexpected http reranker: %+v", adapter)
	}
	if _, err := ResolveRerankerWithEnv("http", empty); err == nil {
		t.Fatal("http reranker without URL must fail")
	}
	if _, err := ResolveRerankerWithEnv("remote-cloud", empty); err == nil {
		t.Fatal("unknown reranker must fail")
	}
}

func TestRecallRerankerEnvOptInAndDefaultOrderUnchanged(t *testing.T) {
	ctx := context.Background()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/rerank" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			Model     string   `json:"model"`
			Query     string   `json:"query"`
			Documents []string `json:"documents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.Query != "alpha project" || body.Model != "local-rerank" || len(body.Documents) != 2 {
			http.Error(w, "bad rerank request", http.StatusBadRequest)
			return
		}
		results := make([]map[string]any, 0, len(body.Documents))
		for i, doc := range body.Documents {
			score := 0.05
			if strings.Contains(doc, "beta") {
				score = 0.95
			}
			results = append(results, map[string]any{"index": i, "relevance_score": score})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
	}))
	defer server.Close()

	seed := func(t *testing.T) (*store.Store, string, string) {
		t.Helper()
		root := t.TempDir()
		s, err := store.Open(store.Config{
			Workspace: root,
			Env: map[string]string{
				"AIOS_HOME":       filepath.Join(root, "home"),
				RerankerEnv:       "http",
				RerankerURLEnv:    server.URL,
				RerankerModelEnv:  "local-rerank",
				RerankerAPIKeyEnv: "test-key",
			},
			LockTimeout:  300 * time.Millisecond,
			PollInterval: time.Millisecond,
		})
		if err != nil {
			t.Fatal(err)
		}
		first, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": "alpha project alpha project alpha project"})
		if err != nil {
			t.Fatal(err)
		}
		second, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": "alpha project beta"})
		if err != nil {
			t.Fatal(err)
		}
		return s, str(first["eventId"]), str(second["eventId"])
	}

	t.Run("env reranker reorders candidates", func(t *testing.T) {
		calls.Store(0)
		s, firstID, secondID := seed(t)
		rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "alpha project", Limit: 5, Space: "default"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 || str(rows[0]["eventId"]) != secondID || str(rows[1]["eventId"]) != firstID {
			t.Fatalf("reranker order mismatch: %v", rows)
		}
		if calls.Load() != 1 {
			t.Fatalf("reranker should be called once, got %d", calls.Load())
		}
	})

	t.Run("unset env keeps default ordering", func(t *testing.T) {
		calls.Store(0)
		root := t.TempDir()
		s, err := store.Open(store.Config{
			Workspace:    root,
			Env:          map[string]string{"AIOS_HOME": filepath.Join(root, "home")},
			LockTimeout:  300 * time.Millisecond,
			PollInterval: time.Millisecond,
		})
		if err != nil {
			t.Fatal(err)
		}
		first, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": "alpha project alpha project alpha project"})
		if err != nil {
			t.Fatal(err)
		}
		second, err := s.Append(ctx, map[string]any{"storage": "file", "space": "default", "text": "alpha project beta"})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := SearchMemoSelected(ctx, s, "file", MemoQuery{Options: Options{Query: "alpha project", Limit: 5, Space: "default"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 || str(rows[0]["eventId"]) != str(first["eventId"]) || str(rows[1]["eventId"]) != str(second["eventId"]) {
			t.Fatalf("default order changed: %v", rows)
		}
		if calls.Load() != 0 {
			t.Fatalf("default setup must not call reranker, got %d", calls.Load())
		}
	})
}
