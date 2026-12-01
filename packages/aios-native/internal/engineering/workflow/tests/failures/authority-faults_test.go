package failures_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// The test-only filesystem seam changes read results at the actual public Rex
// entry. Rex itself parses/rejects them; no private state record is written.
func TestC12PublicReadFailuresRemainErrors(t *testing.T) {
	for _, mode := range []string{"corrupt-read", "inaccessible-read"} {
		t.Run(mode, func(t *testing.T) {
			h, peer, _ := fixture.Coordinated(t)
			ctx := context.Background()
			command := fixture.BeginSkill(t, h)
			peer.Before = func(operation string, _ json.RawMessage) error {
				if operation == "workflow.persist" {
					return syscall.EIO
				}
				return nil
			}
			_, err := h.IngestProviderOutput(ctx, completion(command))
			var failure *workflow.PublicationError
			if !errors.As(err, &failure) {
				t.Fatal(err)
			}
			peer.Before = nil
			record := journal(t, peer.Root)
			target := filepath.Join(peer.Root, ".rex-harness/activations", p.S(record.Get("workflowActivationId"))+".json")
			source := "import fs from 'node:fs';import path from 'node:path';const target=" + string(p.Bytes(j.Str(target), 0)) + ",original=fs.readFileSync;fs.readFileSync=(file,options)=>{if(typeof file==='string'&&path.resolve(file)===target){"
			if mode == "corrupt-read" {
				source += "return typeof options==='string'||options?.encoding?'{not-json':Buffer.from('{not-json');"
			} else {
				source += "const error=new Error('owned test filesystem read denied');error.code='EACCES';throw error;"
			}
			source += "}return original(file,options);};\n"
			program := filepath.Join(peer.Root, "workflow-native-implementation-completion-public-read.mjs")
			if err := os.WriteFile(program, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			urlPath := filepath.ToSlash(program)
			if filepath.VolumeName(program) != "" {
				urlPath = "/" + urlPath
			}
			option := "--import=" + (&url.URL{Scheme: "file", Path: urlPath}).String()
			before := fixture.Authority(t, peer.Root, command)
			persist := peer.Count("workflow.persist")
			t.Setenv("NODE_OPTIONS", option)
			_, err = h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
			t.Setenv("NODE_OPTIONS", "")
			peer.Assert(t, "C12-"+mode, err != nil && persist == peer.Count("workflow.persist") && bytes.Equal(before, fixture.Authority(t, peer.Root, command)), p.Object("publicReadRefused", err != nil, "sourceSHA256", p.Hash([]byte(source)), "privateAuthorityWrites", false, "fixtureMode", mode))
		})
	}
}
