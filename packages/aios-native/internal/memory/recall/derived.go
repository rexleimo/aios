package recall

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	memindex "github.com/rexleimo/aios/packages/aios-native/internal/memory/store/index"
)

func sourceFingerprint(s *store.Store, storage string) string {
	if s == nil || s.MemoRoot == "" {
		return ""
	}
	if storage == "file" || storage == "" {
		path := filepath.Join(s.MemoRoot, "file", "events.jsonl")
		info, err := os.Stat(path)
		if err != nil {
			return "file:missing"
		}
		return "file:" + time.Unix(0, info.ModTime().UnixNano()).UTC().Format(time.RFC3339Nano) + ":" + strings.TrimSpace(time.Duration(info.Size()).String()) + ":" + int64String(info.Size())
	}
	root := filepath.Join(s.MemoRoot, "split", "events")
	var count int
	var total int64
	var newest int64
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		count++
		total += info.Size()
		if stamp := info.ModTime().UnixNano(); stamp > newest {
			newest = stamp
		}
		return nil
	})
	if count == 0 {
		return "split:missing"
	}
	return "split:" + int64String(int64(count)) + ":" + int64String(total) + ":" + int64String(newest)
}

func int64String(v int64) string {
	if v == 0 {
		return "0"
	}
	negative := v < 0
	if negative {
		v = -v
	}
	buf := [20]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if negative {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (x *searcher) openIndex() *memindex.Index {
	if x.idx != nil {
		return x.idx
	}
	if x.s == nil || x.s.MemoRoot == "" {
		return nil
	}
	idx, err := memindex.Open(x.s.MemoRoot)
	if err != nil {
		return nil
	}
	x.idx = idx
	return idx
}

func (x *searcher) closeIndex() {
	if x.idx != nil {
		_ = x.idx.Close()
		x.idx = nil
	}
}

// derivedCandidateLimit bounds the FTS5 candidate set on large stores; small
// stores still score every event so parity-level matching stays exact.
const derivedCandidateLimit = 64

// derivedPool loads events through the rebuildable derived index. It returns
// ok=false on any index problem so the caller falls back to canonical reads.
// Creating the derived index is deferred until canonical events have been read
// successfully, so malformed stores and rejected reads leave no side effects.
func (x *searcher) derivedPool(storage string, options Options) ([]store.Event, bool) {
	if options.SourceValues {
		return nil, false
	}
	if x.s == nil || x.s.MemoRoot == "" {
		return nil, false
	}
	fingerprint := sourceFingerprint(x.s, storage)
	if x.idx == nil && memindex.Exists(x.s.MemoRoot) {
		if opened, err := memindex.Open(x.s.MemoRoot); err == nil {
			x.idx = opened
		}
	}
	if x.idx == nil || !x.idx.Matches(fingerprint) {
		all, err := x.s.Collect(x.ctx, storage, "")
		if err != nil {
			x.closeIndex()
			return nil, false
		}
		if x.idx == nil {
			opened, err := memindex.Open(x.s.MemoRoot)
			if err != nil {
				return nil, false
			}
			x.idx = opened
		}
		if !x.idx.Matches(fingerprint) {
			if err := x.idx.Sync(x.ctx, all, fingerprint); err != nil {
				x.closeIndex()
				return nil, false
			}
		}
	}
	idx := x.idx
	if idx == nil {
		return nil, false
	}
	key := store.SanitizeSpace(options.Space)
	filter := func(rows []store.Event) []store.Event {
		if options.Space == "" {
			return rows
		}
		out := make([]store.Event, 0, len(rows))
		for _, row := range rows {
			if textField(row["spaceKey"]) == key {
				out = append(out, row)
			}
		}
		return out
	}
	limit := derivedCandidateLimit
	if options.Limit > limit {
		limit = options.Limit
	}
	if raw := strings.TrimSpace(x.s.LookupEnv("AIOS_MEMO_DERIVED_CANDIDATE_LIMIT")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if query := strings.TrimSpace(options.Query); query != "" {
		if total, err := idx.Count(x.ctx); err == nil && total > limit {
			searchFilter := memindex.SearchFilter{
				Scope:          "",
				Agent:          store.NormalizeAgent(options.Agent),
				IncludeInvalid: options.IncludeInvalid,
			}
			if options.Space != "" {
				searchFilter.SpaceKey = key
			}
			if options.Scope != "" {
				if normalized, normalizeErr := store.NormalizeScope(options.Scope); normalizeErr == nil {
					searchFilter.Scope = normalized
				}
			}
			ids, err := idx.SearchIDsFiltered(x.ctx, query, searchFilter, limit)
			if err == nil {
				rows, err := idx.EventsByIDs(x.ctx, ids)
				if err == nil {
					return filter(rows), true
				}
			}
		}
	}
	rows, err := idx.Events(x.ctx)
	if err != nil {
		return nil, false
	}
	return filter(rows), true
}

func textField(value any) string {
	if s, ok := value.(string); ok {
		return s
	}
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func (x *searcher) recordAccess(events []store.Event) {
	if len(events) == 0 || x.idx == nil {
		return
	}
	idx := x.idx
	ids := make([]string, 0, len(events))
	for _, event := range events {
		if id := str(event["eventId"]); id != "" {
			ids = append(ids, id)
		}
	}
	_ = idx.RecordAccess(x.ctx, ids, time.Now())
}

// embedCached computes or reuses an embedding vector in the derived index.
func (x *searcher) embedCached(ctx context.Context, embedder Embedder, text string) (Vector, error) {
	idx := x.openIndex()
	if idx == nil {
		return embedder.EmbedText(ctx, text)
	}
	desc, ok := embedder.(EmbedderDescriptor)
	if !ok {
		return embedder.EmbedText(ctx, text)
	}
	provider, model, dims := desc.EmbedderIdentity()
	key := memindex.EmbeddingCacheKey(provider, model, dims)
	digest := contentDigest(text)
	if values, found, err := idx.GetEmbedding(ctx, key, digest); err == nil && found && len(values) > 0 {
		return Vector{Values: values}, nil
	}
	vector, err := embedder.EmbedText(ctx, text)
	if err != nil {
		return Vector{}, err
	}
	storeDims := dims
	if storeDims <= 0 {
		storeDims = len(vector.Values)
		key = memindex.EmbeddingCacheKey(provider, model, storeDims)
	} else if refreshed, ok := embedder.(EmbedderDescriptor); ok {
		if nextProvider, nextModel, nextDims := refreshed.EmbedderIdentity(); nextDims > 0 {
			provider, model, storeDims = nextProvider, nextModel, nextDims
			key = memindex.EmbeddingCacheKey(provider, model, storeDims)
		}
	}
	if putErr := idx.PutEmbedding(ctx, key, provider, model, storeDims, digest, vector.Values); putErr != nil {
		return Vector{}, putErr
	}
	return vector, nil
}
