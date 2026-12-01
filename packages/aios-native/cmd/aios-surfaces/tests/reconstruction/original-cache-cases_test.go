package reconstruction_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	files "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/console-cache"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	cache "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/console/cache"
)

func TestParentOriginalCacheAgeCases(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("AIOS_ORIGINAL_CASES"))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != os.Getenv("AIOS_ORIGINAL_CASES_SHA256") {
		t.Fatal("original case bytes changed")
	}
	var corpus struct{ Cases []json.RawMessage }
	if err = json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, source := range corpus.Cases {
		var c struct {
			ID      string
			Arrange struct {
				Key     string
				At, Now int64
				Payload *v.Value
			}
			Expect map[string]json.RawMessage
		}
		if err = json.Unmarshal(source, &c); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(c.ID, "CACHE-AGE-") {
			continue
		}
		count++
		t.Run(c.ID, func(t *testing.T) {
			owner := cache.Store{Files: files.Files{}, TempDir: t.TempDir(), Clock: cacheClock{at: c.Arrange.Now}}
			entry := v.NewObject(v.Field("at", v.NewNumber(float64(c.Arrange.At))), v.Field("payload", c.Arrange.Payload))
			bytes, err := entry.Encode("", false)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.MkdirAll(owner.Directory(), 0700); err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(owner.File(c.Arrange.Key), bytes, 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(owner.File(c.Arrange.Key))
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			result := owner.WithStale(context.Background(), c.Arrange.Key, func(context.Context) (*v.Value, error) { calls.Add(1); return c.Arrange.Payload, nil }, cache.DefaultTTLMillis)
			actual, err := result.JSON().Encode("", false)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err = json.Unmarshal(actual, &fields); err != nil {
				t.Fatal(err)
			}
			checked := []string{}
			for key, wanted := range c.Expect {
				if key == "noImmediateCollection" {
					if string(wanted) != "true" || calls.Load() != 0 {
						t.Fatal("read triggered collection")
					}
				} else {
					if key != "payload" && key != "cached" && key != "stale" && key != "ageMs" {
						t.Fatal("unhandled original field", key)
					}
					if !jsonEqual(fields[key], wanted) {
						t.Fatalf("%s expected %s actual %s", key, wanted, fields[key])
					}
				}
				checked = append(checked, key)
			}
			after, err := os.Stat(owner.File(c.Arrange.Key))
			if err != nil {
				t.Fatal(err)
			}
			current, err := os.ReadFile(owner.File(c.Arrange.Key))
			if err != nil || string(current) != string(bytes) || !before.ModTime().Equal(after.ModTime()) {
				t.Fatal("cache read changed file", err)
			}
			digest := sha256.Sum256(source)
			observation := map[string]any{"id": c.ID, "definitionSHA256": hex.EncodeToString(digest[:]), "checked": checked, "actual": json.RawMessage(actual), "fixtureUnchanged": true, "collectorCalls": calls.Load(), "resource": "synchronous filesystem read; no process or refresh launched"}
			data, err := json.Marshal(observation)
			if err != nil {
				t.Fatal(err)
			}
			t.Log("original-case-observation=" + string(data))
		})
	}
	if count != 6 {
		t.Fatal("original age case count", count)
	}
}
