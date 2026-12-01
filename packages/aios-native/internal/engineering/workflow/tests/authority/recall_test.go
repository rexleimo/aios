package authority_test

import (
	"bytes"
	"context"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	hookrecall "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/policy/recall"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func TestHookRecallUsesCanonicalGoMemoryAndSourceProjection(t *testing.T) {
	_, peer := fixture.Observed(t)
	ctx := context.Background()
	memory, err := store.Open(store.Config{Workspace: peer.Root})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = memory.ActivateStorage(ctx, "split"); err != nil {
		t.Fatal(err)
	}
	_, err = memory.Append(ctx, map[string]any{"storage": "split", "space": "default", "text": "workflow receipt identity was checked through the public boundary", "scope": "project_shared", "agent": "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	sourceURL := (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(fixture.OracleSourceRoot(), "scripts/lib/foundation/planning/flow/turn-recall.mjs"))}).String()
	declarationURL := (&url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(fixture.OracleSourceRoot(), "scripts/lib/memory/memo/flow/declaration.mjs"))}).String()
	script := "import {buildRecallQueries,collectTurnRecall} from " + string(p.Bytes(j.Str(sourceURL), 0)) + ";\nimport {buildMemoryDeclarationInstruction} from " + string(p.Bytes(j.Str(declarationURL), 0)) + ";\nconst root=process.argv[2];console.log(JSON.stringify({queries:buildRecallQueries('workflow receipt'),block:await collectTurnRecall({rootDir:root,message:'workflow receipt',decision:{disposition:'direct'}}),declaration:buildMemoryDeclarationInstruction()}));\n"
	program := filepath.Join(peer.Root, "recall-oracle.mjs")
	if err = os.WriteFile(program, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	command, cleanup, err := process.Start(ctx, process.Spec{Path: os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), Args: []string{program, peer.Root}, Cwd: peer.Root}, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	err = command.Wait()
	cleanup()
	if err != nil {
		t.Fatalf("source recall oracle: %v %s", err, stderr.String())
	}
	source, err := j.Parse(stdout.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	native := hookrecall.Collect(ctx, hookrecall.Request{Root: peer.Root, Message: "workflow receipt", Decision: p.Object("disposition", "direct")})
	queries, err := hookrecall.Queries("workflow receipt")
	if err != nil {
		t.Fatal(err)
	}
	peer.Assert(t, "hook-recall-source-query-ladder", p.Equal(p.Of(queries), source.Get("queries")), p.Of(queries))
	peer.Assert(t, "hook-recall-source-block", native.Hits > 0 && native.Block == p.S(source.Get("block")), p.Object("native", native.Block, "source", source.Get("block")))
	peer.Assert(t, "hook-memory-declaration-source", hookrecall.Declaration() == p.S(source.Get("declaration")), p.Object("equal", hookrecall.Declaration() == p.S(source.Get("declaration"))))
	peer.Assertions = append(peer.Assertions, p.Object("id", "recall-oracle-source", "path", program, "sha256", p.Hash([]byte(script)), "passed", true))
}
