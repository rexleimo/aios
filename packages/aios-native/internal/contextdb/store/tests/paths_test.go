package store_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb"
	"github.com/rexleimo/aios/packages/aios-native/internal/contextdb/store"
)

func TestMain(m *testing.M) {
	if runtime.GOOS == "windows" {
		approved := filepath.Join(os.Getenv("LOCALAPPDATA"), "Temp", "opencode")
		if err := os.MkdirAll(approved, 0755); err != nil {
			panic(err)
		}
		for _, key := range []string{"TMP", "TEMP", "TMPDIR"} {
			if err := os.Setenv(key, approved); err != nil {
				panic(err)
			}
		}
	}
	os.Exit(m.Run())
}

func TestOpenLazyPathsEnvironmentAndRequiredRealIndex(t *testing.T) {
	root := t.TempDir()
	env := map[string]string{"AIOS_PROJECT_STATE_DIR": " custom-state ", "AIOS_NO_WORKSPACE_REGISTRY": "1"}
	calls := 0
	s, err := store.Open(store.Config{Workspace: filepath.Join(root, " spaced "), Env: env, IndexFactory: func(path string) (contextdb.Index, error) { calls++; return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || !strings.HasSuffix(s.WorkspaceRoot, " spaced ") {
		t.Fatal(s.WorkspaceRoot, calls)
	}
	if _, err = os.Stat(s.Root); !os.IsNotExist(err) {
		t.Fatal("Open created files", err)
	}
	env["AIOS_PROJECT_STATE_DIR"] = "changed"
	if s.LookupEnv("AIOS_PROJECT_STATE_DIR") != " custom-state " {
		t.Fatal("environment was not copied")
	}
	if _, err = s.Ensure(context.Background()); err == nil {
		t.Fatal("nil index counted as ensured")
	}
	if _, err = s.SyncIndex(context.Background(), true); err == nil {
		t.Fatal("nil index counted as synced")
	}
	if _, err = s.RebuildIndex(context.Background()); err == nil {
		t.Fatal("nil index counted as rebuilt")
	}
	legacy := filepath.Join(root, "memory", "context-db")
	if err = os.MkdirAll(legacy, 0755); err != nil {
		t.Fatal(err)
	}
	opened, err := store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": "custom"}})
	if err != nil || opened.Root != legacy {
		t.Fatal(opened, err)
	}
	preferred := filepath.Join(root, "custom", "context-db")
	if err = os.MkdirAll(preferred, 0755); err != nil {
		t.Fatal(err)
	}
	opened, err = store.Open(store.Config{Workspace: root, Env: map[string]string{"AIOS_PROJECT_STATE_DIR": "custom"}})
	if err != nil || opened.Root != preferred {
		t.Fatal(opened, err)
	}
	f := newFixture(t)
	for _, path := range []string{f.s.WorkspaceRoot, filepath.Join(f.s.WorkspaceRoot, " spaced ")} {
		env := map[string]string{"AIOS_PROJECT_STATE_DIR": "./ declared "}
		opened, err := store.Open(store.Config{Workspace: path, Env: env})
		if err != nil {
			t.Fatal(err)
		}
		o := startOracle(t, f.s.Now, env)
		equalJSON(t, contextdb.Record{"state": opened.StateRoot, "root": opened.Root}, o.must("paths", contextdb.Record{"workspaceRoot": path}))
	}
}

func TestLatestFilesystemFallbackAndMalformedMetaTolerance(t *testing.T) {
	f := newFixture(t)
	f.create(t, "first")
	f.advance(time.Second)
	f.create(t, "second")
	write(t, filepath.Join(f.s.Root, "sessions", "bad", "meta.json"), "{broken")
	rows, err := f.s.ListSessions(context.Background())
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	idx := &latestFailure{Index: f.s.Index}
	f.s.Index = idx
	latest, err := f.s.FindLatestSession(context.Background(), "codex", "p")
	if err != nil || latest["sessionId"] != "second" {
		t.Fatal(latest, err)
	}
	missing, err := f.s.FindLatestSession(context.Background(), "different", "p")
	if err != nil || missing != nil {
		t.Fatal(missing, err)
	}
}

type latestFailure struct{ contextdb.Index }

func (i *latestFailure) LatestSession(context.Context, string, string) (contextdb.Record, error) {
	return nil, os.ErrPermission
}

func TestStoreSourceBudgets(t *testing.T) {
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "rex-harness", "src", "index.mjs")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("public Rex standards entry missing")
		}
		root = parent
	}
	t.Run("repository-inventory", func(t *testing.T) {
		scope := "packages/aios-native/internal/contextdb/store"
		result, err := checkStoreStandards(t, root, root, scope)
		if err != nil {
			t.Fatal(err)
		}
		var files, directories []string
		err = filepath.WalkDir(filepath.Join(root, scope), func(file string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(root, file)
			if err != nil {
				return err
			}
			if entry.IsDir() {
				directories = append(directories, filepath.ToSlash(relative))
			} else {
				files = append(files, filepath.ToSlash(relative))
			}
			return nil
		})
		sort.Strings(files)
		sort.Strings(directories)
		if err != nil || len(files) == 0 || !reflect.DeepEqual(result.Files, files) || !reflect.DeepEqual(result.Directories, directories) {
			t.Fatalf("observed worktree coverage: %v\nNode=%+v\nGo files=%v directories=%v", err, result, files, directories)
		}
		for _, rule := range []string{"directoryEntries", "fileLines"} {
			t.Run("repository-config-"+rule, func(t *testing.T) {
				workspace := t.TempDir()
				for _, file := range files {
					write(t, filepath.Join(workspace, file), read(t, filepath.Join(root, file)))
				}
				var config map[string]any
				if err := json.Unmarshal([]byte(read(t, filepath.Join(root, "config", "standards.json"))), &config); err != nil {
					t.Fatal(err)
				}
				config["budgets"].(map[string]any)[rule] = 0
				raw, err := json.Marshal(config)
				if err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(workspace, "config", "standards.json"), string(raw))
				changed, err := checkStoreStandards(t, root, workspace, scope)
				target, found := scope, false
				if rule == "fileLines" {
					target += "/tests/paths_test.go"
				}
				for _, check := range changed.Checks {
					for _, entity := range check.Entities {
						if check.Rule == rule && entity.Path == target && entity.Disposition == "violation" && entity.Limit == 0 {
							found = true
						}
					}
				}
				if err == nil || !found || !reflect.DeepEqual(changed.Files, files) {
					t.Fatalf("real Store input ignored repository config: %+v (%v)", changed, err)
				}
			})
		}
	})
	for _, tc := range []struct {
		name, config, rule, disposition, failure string
		limit                                    int
		empty                                    bool
	}{
		{name: "configured-pass", config: `{"budgets":{"directoryEntries":3,"fileLines":3}}`, rule: "fileLines", disposition: "pass", limit: 3},
		{name: "directory-override", config: `{"budgets":{"directoryEntries":2,"fileLines":3}}`, rule: "directoryEntries", disposition: "violation", limit: 2},
		{name: "all-text-file-override", config: `{"budgets":{"directoryEntries":3,"fileLines":2}}`, rule: "fileLines", disposition: "violation", limit: 2},
		{name: "unknown-config-key", config: `{"budgets":{"directoryEntries":3,"fileLines":3},"unused":true}`, failure: "config-error"},
		{name: "path-override", config: `{"budgets":{"directoryEntries":3,"fileLines":{"default":3,"entries":[{"path":"fixture/plain","budget":1}]}}}`, rule: "fileLines", disposition: "violation", limit: 1},
		{name: "exemption", config: `{"budgets":{"directoryEntries":3,"fileLines":2},"exemptions":{"fileLines":[{"path":"fixture/plain","reason":"isolated fixture"}]}}`, rule: "fileLines", disposition: "exempt", limit: 2},
		{name: "baseline", config: `{"budgets":{"directoryEntries":3,"fileLines":2},"baselines":{"fileLines":[{"path":"fixture/plain","count":3}]}}`, rule: "fileLines", disposition: "baseline", limit: 2},
		{name: "baseline-growth", config: `{"budgets":{"directoryEntries":3,"fileLines":2},"baselines":{"fileLines":[{"path":"fixture/plain","count":2}]}}`, rule: "fileLines", disposition: "violation", limit: 2},
		{name: "malformed-config", config: `{broken`, failure: "config-error"},
		{name: "missing-config", failure: "project config missing"},
		{name: "empty-directory", config: `{}`, empty: true, failure: "empty directory cannot be represented"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			for name, content := range map[string]string{"one.go": "one\n", "two.mts": "one\ntwo\n", "plain": "one\ntwo\nthree\n"} {
				write(t, filepath.Join(workspace, "fixture", name), content)
			}
			if tc.config != "" {
				write(t, filepath.Join(workspace, "config", "standards.json"), tc.config)
			}
			if tc.empty {
				if err := os.Mkdir(filepath.Join(workspace, "fixture", "empty"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			result, err := checkStoreStandards(t, root, workspace, "fixture")
			wantFailure := tc.failure != "" || tc.disposition == "violation"
			if (err != nil) != wantFailure || (tc.failure != "" && !strings.Contains(result.Error, tc.failure)) {
				t.Fatalf("canonical outcome: %+v (%v)", result, err)
			}
			if tc.failure != "" {
				return
			}
			target, found := "fixture/plain", false
			if tc.rule == "directoryEntries" {
				target = "fixture"
			}
			for _, check := range result.Checks {
				for _, entity := range check.Entities {
					if check.Rule == tc.rule && entity.Path == target && entity.Disposition == tc.disposition && entity.Limit == tc.limit {
						found = true
					}
				}
			}
			if !found {
				t.Fatalf("configured canonical disposition missing: %+v", result)
			}
		})
	}
}

type sourceBudgetResult struct {
	Files, Directories []string
	Error              string
	Checks             []struct {
		Rule     string
		Entities []struct {
			Path, Disposition string
			Count, Limit      int
		}
	}
}

func checkStoreStandards(t *testing.T, engineRoot, workspace, scope string) (sourceBudgetResult, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", storeStandardsProgram, engineRoot, workspace, scope)
	cmd.Dir = workspace
	output, err := cmd.CombinedOutput()
	t.Logf("public Rex standards (supplied observed worktree inventory, not tracked Git):\n%s", output)
	var result sourceBudgetResult
	if decodeErr := json.Unmarshal(output, &result); decodeErr != nil {
		t.Fatalf("standards adapter response: %v; command: %v; context: %v", decodeErr, err, ctx.Err())
	}
	return result, err
}

// 中文注释：这里只供给工作树清单和项目配置；度量、预算、豁免与基线处置都归公开 Rex 引擎。
const storeStandardsProgram = `
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
const [engineRoot, rootDir, scope] = process.argv.slice(1);
const { loadProjectConfig, runStandards } = await import(pathToFileURL(path.join(engineRoot, 'rex-harness/src/index.mjs')));
const output = { inventorySource: 'observed worktree including untracked; supplied gitImpl, not actual tracked Git', files: [], directories: [], checks: [], exitCode: 0 };
try {
  const visit = relative => {
    const entries = fs.readdirSync(path.join(rootDir, relative), { withFileTypes: true });
    output.directories.push(relative);
    if (entries.length === 0) throw new Error('empty directory cannot be represented by file-path inventory: ' + relative);
    for (const entry of entries) {
      const file = relative + '/' + entry.name;
      if (entry.isDirectory()) visit(file);
      else output.files.push(file);
    }
  };
  visit(scope);
  output.files.sort();
  output.directories.sort();
  assert.ok(output.files.length > 0, 'no observed files');
  // 中文注释：只适配引擎文档中的两个调用；这不是 Git 跟踪事实，未跟踪文件也必须进入原测试范围。
  const gitImpl = (args, cwd) => {
    assert.equal(cwd, rootDir);
    if (args.join(' ') === 'rev-parse --is-inside-work-tree') return { ok: true, stdout: 'true', stderr: '' };
    assert.deepEqual(args, ['ls-files', '-z']);
    return { ok: true, stdout: Buffer.from(output.files.join('\0') + '\0'), stderr: '' };
  };
  const config = loadProjectConfig({ rootDir });
  if (config.ok) assert.equal(config.configFound, true, 'project config missing');
  for (const rule of ['directoryEntries', 'fileLines']) {
    const result = await runStandards({ rootDir, rule, config, configFound: config.configFound, strict: true,
      gitImpl, extensions: [''], io: { log: line => (output.messages ??= []).push(line) } });
    assert.ok(Number.isInteger(result.exitCode), 'missing canonical exit code');
    output.exitCode = Math.max(output.exitCode, result.exitCode);
    if (result.status === 'config-error') {
      output.error = 'config-error: ' + JSON.stringify(result.errors);
      break;
    }
    assert.equal(result.results?.length, 1, 'missing rule result');
    const check = result.results[0];
    output.checks.push(check);
    assert.equal(check.rule, rule);
    assert.ok(['ok', 'fail'].includes(check.status), 'rule skipped or unmeasurable: ' + check.status);
    const report = check.report;
    assert.ok(report, 'missing canonical report');
    const entities = ['pass', 'exempt', 'baseline', 'violations'].flatMap(key => {
      assert.ok(Array.isArray(report[key]), 'missing dispositions: ' + key);
      return report[key];
    });
    check.entities = entities;
    assert.ok(entities.every(item => Number.isInteger(item.count) && item.count >= 0), 'missing entity counts');
    assert.equal(report.measured, entities.length, 'missing measured count');
    const measured = entities.map(item => item.path).sort();
    const expected = rule === 'fileLines' ? output.files : output.directories;
    assert.ok(expected.every(file => measured.includes(file)), 'incomplete observed inventory coverage');
    if (rule === 'fileLines') assert.deepEqual(measured, expected);
    // 中文注释：完整路径会让公开目录度量额外投影祖先条目；显式披露，不能冒充祖先全目录清单。
    if (rule === 'directoryEntries') output.impliedAncestorDirectories = measured.filter(dir => !expected.includes(dir));
  }
} catch (error) {
  output.error = error.message;
  output.exitCode = 1;
}
console.log(JSON.stringify(output));
process.exitCode = output.exitCode;
`
