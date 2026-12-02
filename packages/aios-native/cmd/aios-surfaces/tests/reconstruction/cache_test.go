package reconstruction_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	files "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/runtime/console-cache"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	cache "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/ops/console/cache"
)

type cacheClock struct{ at int64 }

func (clock cacheClock) Now() time.Time { return time.UnixMilli(clock.at) }

type cacheWriteFault struct {
	files.Files
	file  string
	calls atomic.Int32
}

func (store *cacheWriteFault) Write(ctx context.Context, file string, raw []byte) error {
	if file == store.file {
		store.calls.Add(1)
		return &os.PathError{Op: "write", Path: file, Err: os.ErrPermission}
	}
	return store.Files.Write(ctx, file, raw)
}
func TestOriginalConsoleCache(t *testing.T) {
	var corpus struct {
		Rows []struct {
			ID      string
			Arrange struct {
				Key     string
				At, Now int64
				Payload *v.Value
			}
			Actual         json.RawMessage
			FixturePayload *v.Value
			Tabs           int
		}
	}
	if err := json.Unmarshal(mustRead(t, "testdata/console/original-console-cache-r2.json"), &corpus); err != nil {
		t.Fatal(err)
	}
	for _, row := range corpus.Rows {
		t.Run(row.ID, func(t *testing.T) {
			owner := cache.Store{Files: files.Files{}, TempDir: t.TempDir(), Clock: cacheClock{at: row.Arrange.Now}}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if row.ID != "CACHE-CONCURRENT-REFRESH" {
				entry := v.NewObject(v.Field("at", v.NewNumber(float64(row.Arrange.At))), v.Field("payload", row.Arrange.Payload))
				raw, err := entry.Encode("", false)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.MkdirAll(owner.Directory(), 0755); err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(owner.File(row.Arrange.Key), raw, 0600); err != nil {
					t.Fatal(err)
				}
				var calls atomic.Int32
				view := owner.WithStale(ctx, row.Arrange.Key, func(context.Context) (*v.Value, error) { calls.Add(1); return row.Arrange.Payload, nil }, cache.DefaultTTLMillis)
				actual, err := view.JSON().Encode("", false)
				if err != nil {
					t.Fatal(err)
				}
				if !jsonEqual(actual, row.Actual) {
					t.Fatalf("Original cache mismatch: want %s; got %s", row.Actual, actual)
				}
				if calls.Load() != 0 || !bytes.Equal(raw, mustRead(t, owner.File(row.Arrange.Key))) {
					t.Fatal("Read path collected or mutated snapshot")
				}
				var frozen struct{ Expect map[string]json.RawMessage }
				decodeFrozen(t, row.ID, &frozen)
				var values map[string]json.RawMessage
				if err = json.Unmarshal(actual, &values); err != nil {
					t.Fatal(err)
				}
				for key, wanted := range frozen.Expect {
					if key == "noImmediateCollection" {
						if string(wanted) != "true" || calls.Load() != 0 {
							t.Fatal("Immediate collection")
						}
						continue
					}
					if !jsonEqual(values[key], wanted) {
						t.Fatalf("Frozen %s: %s != %s", key, values[key], wanted)
					}
				}
				return
			}
			var frozen struct {
				Arrange struct {
					Tabs        int
					WriteResult string
				}
				Expect struct {
					AllPayloads                                                                                         []*v.Value
					SharedPromise, CacheFailureNonfatal, FollowupAfterSettlementStartsNewCollection, NoDanglingInflight bool
				}
			}
			decodeFrozen(t, row.ID, &frozen)
			if row.Tabs != frozen.Arrange.Tabs || row.Tabs != len(frozen.Expect.AllPayloads) {
				t.Fatal("Frozen caller set changed")
			}
			if !frozen.Expect.SharedPromise || !frozen.Expect.CacheFailureNonfatal || !frozen.Expect.FollowupAfterSettlementStartsNewCollection || !frozen.Expect.NoDanglingInflight {
				t.Fatal("Frozen concurrency contract changed")
			}
			if frozen.Arrange.WriteResult != "EACCES" {
				t.Fatal("Frozen IO fault changed")
			}
			if err := os.MkdirAll(owner.Directory(), 0755); err != nil {
				t.Fatal(err)
			}
			cachePath := owner.File("concurrent")
			const unavailable = "unavailable cache bytes\n"
			if err := os.WriteFile(cachePath, []byte(unavailable), 0600); err != nil {
				t.Fatal(err)
			}
			fault := &cacheWriteFault{file: cachePath}
			owner.Files = fault
			source := filepath.Join(owner.TempDir, "owner.json")
			raw, err := row.FixturePayload.Encode("", false)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(source, raw, 0600); err != nil {
				t.Fatal(err)
			}
			started, release := make(chan struct{}), make(chan struct{})
			var loads atomic.Int32
			load := func(ctx context.Context) (*v.Value, error) {
				if loads.Add(1) == 1 {
					close(started)
				}
				select {
				case <-release:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				raw, err := os.ReadFile(source)
				if err != nil {
					return nil, err
				}
				return v.Parse(raw)
			}
			pending := make([]*cache.Pending, row.Tabs)
			for index := range pending {
				pending[index] = owner.WithStale(ctx, "concurrent", load, cache.DefaultTTLMillis).Refresh()
			}
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			if loads.Load() != 1 {
				t.Fatal("Duplicate collection")
			}
			for _, task := range pending {
				if task != pending[0] {
					t.Fatal("Refresh identity not shared")
				}
			}
			close(release)
			var first *v.Value
			for index, task := range pending {
				payload, err := task.Wait(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if first == nil {
					first = payload
				} else if payload != first {
					t.Fatal("Payload identity not shared")
				}
				if !jsonEqual(marshalValue(t, payload), raw) || !jsonEqual(marshalValue(t, payload), marshalValue(t, frozen.Expect.AllPayloads[index])) {
					t.Fatal("Owner/frozen payload bytes lost")
				}
			}
			next := owner.WithStale(ctx, "concurrent", load, cache.DefaultTTLMillis).Refresh()
			if next == pending[0] {
				t.Fatal("Settled inflight retained")
			}
			if _, err = next.Wait(ctx); err != nil {
				t.Fatal(err)
			}
			if loads.Load() != 2 || fault.calls.Load() != 2 {
				t.Fatal("Follow-up collection/write absent")
			}
			if string(mustRead(t, cachePath)) != unavailable {
				t.Fatal("Cache failure changed owned obstacle")
			}
			for _, task := range append(pending, next) {
				select {
				case <-task.Done():
				default:
					t.Fatal("Refresh goroutine not joined")
				}
			}
		})
	}
}
func jsonEqual(left, right []byte) bool {
	var a, b any
	if json.Unmarshal(left, &a) != nil || json.Unmarshal(right, &b) != nil {
		return false
	}
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
func marshalValue(t *testing.T, value *v.Value) []byte {
	t.Helper()
	raw, err := value.Encode("", false)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestParentOriginalCacheAgeCases(t *testing.T) {
	type cacheAgeCase struct {
		id     string
		key    string
		at     int64
		now    int64
		stale  bool
		ageMs  float64
		cached bool
	}
	ttl := int64(cache.DefaultTTLMillis)
	maxStale := int64(cache.MaxStaleMillis)
	cases := []cacheAgeCase{
		{id: "CACHE-AGE-01-zero", key: "zero", at: 1_700_000_000_000, now: 1_700_000_000_000, cached: true, stale: false, ageMs: 0},
		{id: "CACHE-AGE-02-ttl-exact", key: "ttl-exact", at: 1_700_000_000_000, now: 1_700_000_000_000 + ttl, cached: true, stale: false, ageMs: float64(ttl)},
		{id: "CACHE-AGE-03-stale-min", key: "stale-min", at: 1_700_000_000_000, now: 1_700_000_000_000 + ttl + 1, cached: true, stale: true, ageMs: float64(ttl + 1)},
		{id: "CACHE-AGE-04-max-stale-exact", key: "max-stale", at: 1_700_000_000_000, now: 1_700_000_000_000 + maxStale, cached: true, stale: true, ageMs: float64(maxStale)},
		{id: "CACHE-AGE-05-clock-skew", key: "skew", at: 1_700_000_010_000, now: 1_700_000_000_000, cached: false, stale: true, ageMs: 0},
		{id: "CACHE-AGE-06-expired-past-max", key: "expired", at: 1_700_000_000_000, now: 1_700_000_000_000 + maxStale + 1, cached: false, stale: true, ageMs: 0},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			payload := v.NewObject(v.Field("case", v.NewString(c.id)))
			owner := cache.Store{Files: files.Files{}, TempDir: t.TempDir(), Clock: cacheClock{at: c.now}}
			entry := v.NewObject(v.Field("at", v.NewNumber(float64(c.at))), v.Field("payload", payload))
			raw, err := entry.Encode("", false)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.MkdirAll(owner.Directory(), 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(owner.File(c.key), raw, 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(owner.File(c.key))
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			result := owner.WithStale(context.Background(), c.key, func(context.Context) (*v.Value, error) { calls.Add(1); return payload, nil }, cache.DefaultTTLMillis)
			if calls.Load() != 0 {
				t.Fatal("cache read triggered immediate collection")
			}
			actual, err := result.JSON().Encode("", false)
			if err != nil {
				t.Fatal(err)
			}
			var decoded struct {
				Cached  bool            `json:"cached"`
				Stale   bool            `json:"stale"`
				AgeMs   float64         `json:"ageMs"`
				Payload json.RawMessage `json:"payload"`
			}
			if err = json.Unmarshal(actual, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.Cached != c.cached || decoded.Stale != c.stale || decoded.AgeMs != c.ageMs {
				t.Fatalf("%s mismatch: got %+v want cached=%t stale=%t ageMs=%v", c.id, decoded, c.cached, c.stale, c.ageMs)
			}
			after, err := os.Stat(owner.File(c.key))
			if err != nil {
				t.Fatal(err)
			}
			current, err := os.ReadFile(owner.File(c.key))
			if err != nil || string(current) != string(raw) || !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("cache read mutated cache file", err)
			}
		})
	}
}
