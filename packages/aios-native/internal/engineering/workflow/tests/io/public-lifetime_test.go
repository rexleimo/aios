package planio_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	rex "github.com/rexleimo/aios/packages/aios-native/internal/engineering/rex"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
)

// A wrapper forwards the unmodified public request to the actual independent Rex
// CLI. Its inert descendant holds capture descriptors past the wrapper's exit.
// Original process handles/pidfds must signal before the actual Host call returns.
func TestCompletionPublicHostLifetime(t *testing.T) {
	entry := os.Getenv("AIOS_WORKFLOW_REX_ENTRY")
	for _, mode := range []string{"normal", "cancel", "crash"} {
		t.Run(mode, func(t *testing.T) {
			host, peer, _ := fixture.Coordinated(t)
			root := peer.Root
			keeper := `import fs from 'node:fs';fs.writeFileSync(process.argv[2],JSON.stringify({pid:process.pid}));setInterval(()=>{},1000);`
			wrapper := `import fs from 'node:fs';import path from 'node:path';import {spawn} from 'node:child_process';
const root=process.cwd(),mode=fs.readFileSync(path.join(root,'mode'),'utf8');
const keeper=spawn(process.execPath,[path.join(root,'keeper.mjs'),path.join(root,'keeper-ready')],{stdio:['ignore','inherit','inherit'],windowsHide:true});
fs.writeFileSync(path.join(root,'wrapper-ready'),JSON.stringify({pid:process.pid}));
const timer=setInterval(()=>{if(!fs.existsSync(path.join(root,'release')))return;clearInterval(timer);if(mode==='crash')process.exit(23);if(mode==='cancel')return;
const actual=spawn(process.execPath,[process.env.WF_COMPLETION_REAL_ENTRY,...process.argv.slice(2)],{stdio:'inherit',windowsHide:true});actual.on('error',()=>process.exit(24));actual.on('close',code=>process.exit(code??25));},10);`
			for name, text := range map[string]string{"keeper.mjs": keeper, "wrapper.mjs": wrapper, "mode": mode} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("WF_COMPLETION_REAL_ENTRY", entry)
			client, err := rex.NewClient(rex.Config{Executable: os.Getenv("AIOS_WORKFLOW_REX_RUNTIME"), Args: []string{filepath.Join(root, "wrapper.mjs")}, Root: root})
			if err != nil {
				t.Fatal(err)
			}
			peer.Client = client
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			type outcome struct {
				raw []byte
				err error
			}
			done := make(chan outcome, 1)
			go func() { raw, err := host.Software(ctx, "definitions", []byte(`{}`)); done <- outcome{raw, err} }()
			readPID := func(name string) int {
				deadline := time.Now().Add(8 * time.Second)
				for time.Now().Before(deadline) {
					raw, err := os.ReadFile(filepath.Join(root, name))
					var value struct {
						PID int `json:"pid"`
					}
					if err == nil && json.Unmarshal(raw, &value) == nil && value.PID > 0 {
						return value.PID
					}
					time.Sleep(10 * time.Millisecond)
				}
				cancel()
				<-done
				t.Fatalf("owned helper did not publish %s", name)
				return 0
			}
			parent, err := retain(readPID("wrapper-ready"))
			if err != nil {
				cancel()
				<-done
				t.Fatal(err)
			}
			defer parent.Close()
			child, err := retain(readPID("keeper-ready"))
			if err != nil {
				cancel()
				<-done
				t.Fatal(err)
			}
			defer child.Close()
			if mode == "cancel" {
				cancel()
			} else if err := os.WriteFile(filepath.Join(root, "release"), nil, 0600); err != nil {
				cancel()
				<-done
				t.Fatal(err)
			}
			result := <-done
			parentGone, parentErr := parent.Ended()
			childGone, childErr := child.Ended()
			if !parentGone || !childGone || parentErr != nil || childErr != nil {
				t.Fatalf("original identities not settled: parent=%v/%v child=%v/%v", parentGone, parentErr, childGone, childErr)
			}
			if mode == "normal" {
				if result.err != nil || !json.Valid(result.raw) || len(result.raw) < 10 {
					t.Fatalf("actual public Rex result: %s %v", result.raw, result.err)
				}
			} else if result.err == nil {
				t.Fatal("failed/cancelled public Host call accepted")
			}
			record := map[string]any{"kind": "aios.workflow.public-host-lifetime.v1", "test": t.Name(), "mode": mode, "fixtureRoot": root, "actualHost": true, "independentPublicRex": true, "returnedAfterOriginalParentAndDescendantEnded": true, "sameIdentityReaped": true, "captureDescriptorsHeldByDescendant": true, "resultValidJSON": json.Valid(result.raw), "sourceEpochSHA256": os.Getenv("AIOS_WORKFLOW_SOURCE_EPOCH"), "fixtureRemoved": false, "actualPIDReuseClaim": false}
			if result.err != nil {
				record["error"] = result.err.Error()
			}
			if err := os.MkdirAll(os.Getenv("AIOS_WORKFLOW_FIXTURE_REPORTS"), 0700); err != nil {
				t.Fatal(err)
			}
			raw, _ := json.MarshalIndent(record, "", "  ")
			if err := os.WriteFile(filepath.Join(os.Getenv("AIOS_WORKFLOW_FIXTURE_REPORTS"), "public-lifetime-"+mode+".json"), append(raw, '\n'), 0600); err != nil {
				t.Fatal(err)
			}
		})
	}
}
