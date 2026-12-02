package views_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	cli "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/team/bindings/orchestration/learning/views"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
)

func TestHUDRepeatedFileTailAndSessionIndexCacheMatchesOriginalPublicSDK(t *testing.T) {
	registry := defaultRegistry()
	root := t.TempDir()

	writeFiles(t, root, map[string]string{
		".aios/context-db/sessions/s-01/meta.json":            `{"sessionId":"s-01","agent":"codex-cli","status":"running","createdAt":"2026-04-01T10:00:00.000Z","updatedAt":"2026-04-01T10:00:00.000Z"}`,
		".aios/context-db/sessions/s-01/state.json":           `{"step":1}`,
		".aios/context-db/sessions/s-01/l1-checkpoints.jsonl": "{\"seq\":1,\"status\":\"running\",\"summary\":\"cp-1\"}\n",
		".aios/context-db/sessions/s-01/l2-events.jsonl":      "{\"id\":\"ev-1\",\"seq\":1,\"ts\":\"2026-04-01T10:00:00.000Z\",\"kind\":\"verification.quality-gate\",\"turn\":{\"turnId\":\"t-1\",\"outcome\":\"passed\",\"environment\":\"local\",\"nextStateRefs\":[]}}\n",
	})

	baseStamp := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	if err := filepath.Walk(root, func(file string, _ os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(file, baseStamp, baseStamp)
	}); err != nil {
		t.Fatal(err)
	}

	data := testContext(root)
	defer data.Close()

	at := baseStamp
	owner := &views.Operations{Context: data, Registry: registry, Now: func() time.Time { return at }, CacheNow: func() time.Time { return at }}

	type step struct {
		name     string
		clock    time.Time
		preserve []string
		put      map[string]string
		options  string
		check    func(t *testing.T, actual p.Value)
	}

	steps := []step{
		{
			name:    "initial-read",
			clock:   baseStamp,
			options: `{"provider":"codex"}`,
			check: func(t *testing.T, actual p.Value) {
				if actual.Get("selection").Get("sessionId").Text != "s-01" {
					t.Fatalf("expected s-01, got %s", actual.Get("selection").Get("sessionId").Text)
				}
				if actual.Get("latestCheckpoint").Get("summary").Text != "cp-1" {
					t.Fatalf("expected cp-1, got %s", actual.Get("latestCheckpoint").Get("summary").Text)
				}
				if actual.Get("latestQualityGate").Get("eventId").Text != "ev-1" {
					t.Fatalf("expected ev-1, got %s", actual.Get("latestQualityGate").Get("eventId").Text)
				}
			},
		},
		{
			name:     "session-index-cached-within-30s-when-dir-mtime-preserved",
			clock:    baseStamp.Add(10 * time.Second),
			preserve: []string{".aios/context-db/sessions"},
			put: map[string]string{
				".aios/context-db/sessions/s-02/meta.json": `{"sessionId":"s-02","agent":"codex-cli","status":"running","createdAt":"2026-04-01T10:00:10.000Z","updatedAt":"2026-04-01T10:00:10.000Z"}`,
			},
			options: `{"provider":"codex"}`,
			check: func(t *testing.T, actual p.Value) {
				if actual.Get("selection").Get("sessionId").Text != "s-01" {
					t.Fatalf("session index should stay cached within 30s TTL; got %s", actual.Get("selection").Get("sessionId").Text)
				}
			},
		},
		{
			name:  "tail-file-append-invalidates-checkpoint-and-quality-cache",
			clock: baseStamp.Add(15 * time.Second),
			put: map[string]string{
				".aios/context-db/sessions/s-01/l1-checkpoints.jsonl": "{\"seq\":1,\"status\":\"running\",\"summary\":\"cp-1\"}\nnot-json\n{\"seq\":2,\"status\":\"done\",\"summary\":\"cp-2\"}\n",
				".aios/context-db/sessions/s-01/l2-events.jsonl":      "{\"id\":\"ev-1\",\"seq\":1,\"ts\":\"2026-04-01T10:00:00.000Z\",\"kind\":\"verification.quality-gate\",\"turn\":{\"turnId\":\"t-1\",\"outcome\":\"passed\",\"environment\":\"local\",\"nextStateRefs\":[]}}\n{\"id\":\"ev-2\",\"seq\":2,\"ts\":\"2026-04-01T10:00:15.000Z\",\"kind\":\"verification.quality-gate\",\"turn\":{\"turnId\":\"t-2\",\"outcome\":\"failed\",\"environment\":\"local\",\"nextStateRefs\":[\"category:test\"]}}\n{\"id\":\"ev-3\",\"seq\":3,\"kind\":\"other\"}\n",
			},
			options: `{"provider":"codex"}`,
			check: func(t *testing.T, actual p.Value) {
				if actual.Get("selection").Get("sessionId").Text != "s-01" {
					t.Fatalf("expected s-01, got %s", actual.Get("selection").Get("sessionId").Text)
				}
				if actual.Get("latestCheckpoint").Get("summary").Text != "cp-2" {
					t.Fatalf("expected cp-2 after append, got %s", actual.Get("latestCheckpoint").Get("summary").Text)
				}
				if actual.Get("latestQualityGate").Get("eventId").Text != "ev-2" || actual.Get("latestQualityGate").Get("failureCategory").Text != "test" {
					t.Fatalf("expected ev-2/test after append, got %v", actual.Get("latestQualityGate"))
				}
			},
		},
		{
			name:    "session-index-refreshes-after-30s-ttl",
			clock:   baseStamp.Add(31 * time.Second),
			options: `{"provider":"codex"}`,
			check: func(t *testing.T, actual p.Value) {
				if actual.Get("selection").Get("sessionId").Text != "s-02" {
					t.Fatalf("session index should refresh after 30s TTL; got %s", actual.Get("selection").Get("sessionId").Text)
				}
				if !actual.Get("latestCheckpoint").Nullish() {
					t.Fatalf("expected null checkpoint for s-02, got %v", actual.Get("latestCheckpoint"))
				}
			},
		},
	}

	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			at = s.clock
			stamps := map[string]os.FileInfo{}
			for _, file := range s.preserve {
				info, err := os.Stat(filepath.Join(root, filepath.FromSlash(file)))
				if err != nil {
					t.Fatal(err)
				}
				stamps[file] = info
			}
			writeFiles(t, root, s.put)
			for file, info := range stamps {
				if err := os.Chtimes(filepath.Join(root, filepath.FromSlash(file)), info.ModTime(), info.ModTime()); err != nil {
					t.Fatal(err)
				}
			}
			request, _ := p.Stringify(p.Obj(p.Field("schemaVersion", p.Num(1)), p.Field("op", p.Str("team-hud-state")), p.Field("inputs", parseJSON(t, s.options))), 0)
			var output bytes.Buffer
			if err := cli.SDK(context.Background(), bytes.NewReader(request), &output, team.Application{Operations: owner}); err != nil {
				t.Fatal(err)
			}
			actual, err := p.Parse(output.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			s.check(t, actual)
		})
	}
}

func TestCandidateLatestNameCachePreservesOriginalRepeatedReadQuirks(t *testing.T) {
	registry := defaultRegistry()
	root := t.TempDir()

	candV1 := `{"kind":"learn-eval.skill-candidate","persistedAt":"2026-04-01T11:00:00.000Z","generatedAt":"2026-04-01T11:00:00.000Z","candidate":{"skillId":"skill-v1","scope":"repo","patchHint":"hint-v1"},"lessonCluster":{"failureClass":"err-v1","kind":"repeated","count":1},"evidence":{"sourceArtifactPath":"a1.json"},"review":{"mode":"manual","status":"candidate","sourceDraftTargetId":"draft-1"}}`
	candV1Mutated := `{"kind":"learn-eval.skill-candidate","persistedAt":"2026-04-01T11:00:05.000Z","generatedAt":"2026-04-01T11:00:05.000Z","candidate":{"skillId":"skill-v1-mutated","scope":"repo","patchHint":"hint-v1-mutated"},"lessonCluster":{"failureClass":"err-v1-mutated","kind":"repeated","count":9},"evidence":{"sourceArtifactPath":"a1.json"},"review":{"mode":"manual","status":"candidate","sourceDraftTargetId":"draft-1"}}`
	candV2 := `{"kind":"learn-eval.skill-candidate","persistedAt":"2026-04-01T11:05:00.000Z","generatedAt":"2026-04-01T11:05:00.000Z","candidate":{"skillId":"skill-v2","scope":"repo","patchHint":"hint-v2"},"lessonCluster":{"failureClass":"err-v2","kind":"regression","count":2},"evidence":{"sourceArtifactPath":"a2.json"},"review":{"mode":"manual","status":"candidate","sourceDraftTargetId":"draft-2"}}`

	writeFiles(t, root, map[string]string{
		".aios/context-db/sessions/synthetic/meta.json":                                       `{"sessionId":"synthetic","agent":"codex-cli","status":"running","createdAt":"2026-04-01T11:00:00.000Z","updatedAt":"2026-04-01T11:00:00.000Z"}`,
		".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110000Z.json": candV1,
	})

	data := testContext(root)
	defer data.Close()
	owner := &views.Operations{Context: data, Registry: registry}

	steps := []struct {
		name     string
		cacheMs  int64
		nowISO   string
		put      map[string]string
		remove   []string
		expected string
	}{
		{
			name:     "initial-read-populates-latest-cache",
			cacheMs:  1000,
			nowISO:   "2026-04-01T12:00:00.000Z",
			expected: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:00.000Z","provider":"codex","sessionId":"synthetic","draftId":null,"skillCandidateLimit":6,"candidateCount":1,"candidates":[{"skillId":"skill-v1","scope":"repo","failureClass":"err-v1","lessonKind":"repeated","lessonCount":1,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-1","sourceArtifactPath":"a1.json","artifactPath":".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110000Z.json","patchHint":"hint-v1"}]}`,
		},
		{
			name:    "same-name-overwrite-retains-cached-latest-across-ttl-refresh",
			cacheMs: 5000,
			nowISO:  "2026-04-01T12:00:04.000Z",
			put: map[string]string{
				".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110000Z.json": candV1Mutated,
			},
			expected: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:04.000Z","provider":"codex","sessionId":"synthetic","draftId":null,"skillCandidateLimit":6,"candidateCount":1,"candidates":[{"skillId":"skill-v1","scope":"repo","failureClass":"err-v1","lessonKind":"repeated","lessonCount":1,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-1","sourceArtifactPath":"a1.json","artifactPath":".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110000Z.json","patchHint":"hint-v1"}]}`,
		},
		{
			name:    "newer-filename-after-ttl-replaces-latest-and-reads-mutated-older-file",
			cacheMs: 9000,
			nowISO:  "2026-04-01T12:00:08.000Z",
			put: map[string]string{
				".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110500Z.json": candV2,
			},
			expected: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:08.000Z","provider":"codex","sessionId":"synthetic","draftId":null,"skillCandidateLimit":6,"candidateCount":2,"candidates":[{"skillId":"skill-v2","scope":"repo","failureClass":"err-v2","lessonKind":"regression","lessonCount":2,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-2","sourceArtifactPath":"a2.json","artifactPath":".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110500Z.json","patchHint":"hint-v2"},{"skillId":"skill-v1-mutated","scope":"repo","failureClass":"err-v1-mutated","lessonKind":"repeated","lessonCount":9,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-1","sourceArtifactPath":"a1.json","artifactPath":".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110000Z.json","patchHint":"hint-v1-mutated"}]}`,
		},
		{
			name:     "removing-newer-filename-after-ttl-re-reads-remaining-latest",
			cacheMs:  13000,
			nowISO:   "2026-04-01T12:00:12.000Z",
			remove:   []string{".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110500Z.json"},
			expected: `{"schemaVersion":1,"generatedAt":"2026-04-01T12:00:12.000Z","provider":"codex","sessionId":"synthetic","draftId":null,"skillCandidateLimit":6,"candidateCount":1,"candidates":[{"skillId":"skill-v1-mutated","scope":"repo","failureClass":"err-v1-mutated","lessonKind":"repeated","lessonCount":9,"reviewMode":"manual","reviewStatus":"candidate","sourceDraftTargetId":"draft-1","sourceArtifactPath":"a1.json","artifactPath":".aios/context-db/sessions/synthetic/artifacts/skill-candidate-20260401T110000Z.json","patchHint":"hint-v1-mutated"}]}`,
		},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			writeFiles(t, root, step.put)
			for _, file := range step.remove {
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(file))); err != nil {
					t.Fatal(err)
				}
			}
			at, err := time.Parse(time.RFC3339Nano, step.nowISO)
			if err != nil {
				t.Fatal(err)
			}
			owner.Now = func() time.Time { return at }
			owner.CacheNow = func() time.Time { return time.UnixMilli(step.cacheMs) }
			result, err := owner.Candidates(context.Background(), "list", p.Obj(p.Field("sessionId", p.Str("synthetic")), p.Field("json", p.Bool(true))))
			if err != nil {
				t.Fatal(err)
			}
			expectedVal := parseJSON(t, step.expected)
			actual, _ := p.Stringify(result.Result, 0)
			expected, _ := p.Stringify(expectedVal, 0)
			if !bytes.Equal(actual, expected) {
				t.Fatalf("original repeated-read cache contract changed\nnative=%s\nsource=%s", actual, expected)
			}
			expectedStdout, _ := p.Stringify(expectedVal, 2)
			if result.Output != string(expectedStdout)+"\n" {
				t.Fatalf("cache changed public output\nnative=%q\nsource=%q", result.Output, string(expectedStdout)+"\n")
			}
		})
	}
}
