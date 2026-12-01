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
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestActualHostDurableBarriers(t *testing.T) {
	ctx := context.Background()
	t.Run("C01-before-prepared", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		before := fixture.Authority(t, peer.Root, command)
		persist := peer.Count("workflow.persist")
		state.Before = func(op string, v j.Value) error {
			if op == "SaveJournal" && p.S(v.Get("phase")) == "prepared" {
				return syscall.EIO
			}
			return nil
		}
		_, err := h.IngestProviderOutput(ctx, completion(command))
		peer.Assert(t, "C01", err != nil && persist == peer.Count("workflow.persist") && bytes.Equal(before, fixture.Authority(t, peer.Root, command)), p.Object("refusedBeforePersist", err != nil, "fixtureRetained", true))
	})
	t.Run("C02-document-first-cleanup", func(t *testing.T) {
		h, peer, _ := fixture.Coordinated(t)
		target := filepath.Join(peer.Root, ".aios/planning/active.json")
		if err := os.MkdirAll(target, 0700); err != nil {
			t.Fatal(err)
		}
		_, err := h.Plan(ctx, workflow.PlanOperation{Kind: "start", Parameters: p.Bytes(p.Object("title", "Document first refusal", "workItem", "document-refusal"), 0)})
		entries, readErr := os.ReadDir(filepath.Join(peer.Root, "docs/plans"))
		peer.Assert(t, "C02", err != nil && readErr == nil && len(entries) == 0 && peer.Count("workflow.persist") == 0, p.Object("refused", err != nil, "remainingDocuments", len(entries)))
	})
	t.Run("C04-projected-response-lost", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		state.After = func(op string, v j.Value) error {
			if op == "SaveJournal" && p.S(v.Get("operation")) == "hosted-evidence" && p.S(v.Get("phase")) == "projected" {
				return syscall.EIO
			}
			return nil
		}
		_, err := h.IngestProviderOutput(ctx, completion(command))
		var failure *workflow.PublicationError
		if !errors.As(err, &failure) {
			t.Fatalf("lost response has no transaction handle: %v", err)
		}
		state.After = nil
		before := fixture.Authority(t, peer.Root, command)
		advance, persist := peer.Count("workflow.advance"), peer.Count("workflow.persist")
		first, err := h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
		if err != nil {
			t.Fatal(err)
		}
		second, err := h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
		if err != nil {
			t.Fatal(err)
		}
		a, _ := j.Parse(first)
		b, _ := j.Parse(second)
		peer.Assert(t, "C04", p.Equal(a, b) && bytes.Equal(before, fixture.Authority(t, peer.Root, command)) && advance == peer.Count("workflow.advance") && persist == peer.Count("workflow.persist"), p.Object("sameResult", p.Equal(a, b), "transactionId", failure.TransactionID))
	})
	for _, id := range []string{"C05", "C06"} {
		t.Run(id+"-context-confirmation", func(t *testing.T) {
			h, peer, state := fixture.Coordinated(t)
			active := fixture.Plan(t, h, "start", p.Object("title", "Explicit context barriers", "workItem", "context-barrier"))
			taskID := p.S(active.Get("tasks").Items[0].Get("id"))
			if err := os.WriteFile(filepath.Join(peer.Root, "owned.go"), []byte("package owned\n"), 0600); err != nil {
				t.Fatal(err)
			}
			fixture.Plan(t, h, "task", p.Object("taskId", taskID, "targets", []string{"owned.go"}, "proposeContext", true))
			if id == "C05" {
				state.Before = func(op string, v j.Value) error {
					if op == "Task" && v.Get("contextCandidateConfirmationId").Truthy() {
						return syscall.EIO
					}
					return nil
				}
			} else {
				state.Before = func(op string, v j.Value) error {
					if op == "PublishContext" && p.S(v.Get("status")) == "confirmed" {
						return syscall.EIO
					}
					return nil
				}
			}
			_, err := h.Plan(ctx, workflow.PlanOperation{Kind: "task", Parameters: p.Bytes(p.Object("taskId", taskID, "confirmContextCandidates", true), 0)})
			if err == nil {
				t.Fatal("context barrier did not fail")
			}
			raw, err := state.Store.ReadContext(taskID)
			if err != nil {
				t.Fatal(err)
			}
			proposal, _ := j.Parse(raw)
			confirmationID := p.S(proposal.Get("confirmation").Get("confirmationId"))
			refs := proposal.Get("confirmation").Get("selectedRefs")
			state.Before = nil
			recovered := fixture.Plan(t, h, "task", p.Object("taskId", taskID, "confirmContextCandidates", true, "candidateRefs", []string{"unissued.go"}))
			again := fixture.Plan(t, h, "task", p.Object("taskId", taskID, "confirmContextCandidates", true))
			peer.Assert(t, id, confirmationID != "" && confirmationID == p.S(recovered.Get("proposal").Get("confirmation").Get("confirmationId")) && p.Equal(refs, recovered.Get("proposal").Get("confirmation").Get("selectedRefs")) && p.Equal(recovered, again), p.Object("retainedConfirmation", confirmationID, "selectedRefs", refs, "idempotent", p.Equal(recovered, again)))
		})
	}
	t.Run("C11-activation-written-index-failed", func(t *testing.T) {
		h, peer, _ := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		presented := peer.Invoke(t, "workflow.find", p.Object("activationId", command.Get("activationId")))
		key := p.S(presented.Get("workflow").Get("workItemKey"))
		index := filepath.Join(peer.Root, ".rex-harness/workflows", p.Hash([]byte(key))+".json")
		backup := index + ".owned-before"
		peer.Before = func(operation string, _ json.RawMessage) error {
			if operation == "workflow.persist" {
				if err := os.Rename(index, backup); err != nil {
					return err
				}
				return os.Mkdir(index, 0700)
			}
			return nil
		}
		_, err := h.IngestProviderOutput(ctx, completion(command))
		var failure *workflow.PublicationError
		if !errors.As(err, &failure) {
			t.Fatalf("index failure has no handle: %v", err)
		}
		peer.Before = nil
		if err := os.Remove(index); err != nil {
			t.Fatal(err)
		}
		record := journal(t, peer.Root)
		byID := peer.Invoke(t, "workflow.read", p.Object("workflowActivationId", record.Get("workflowActivationId")))
		advance, persist := peer.Count("workflow.advance"), peer.Count("workflow.persist")
		_, err = h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
		if err != nil {
			t.Fatal(err)
		}
		indexed := peer.Invoke(t, "workflow.read", p.Object("workItemKey", key))
		peer.Assert(t, "C11", p.Equal(byID.Get("workflow"), record.Get("candidate")) && p.Equal(indexed.Get("workflow"), record.Get("candidate")) && advance == peer.Count("workflow.advance") && peer.Count("workflow.persist") == persist+1, p.Object("indexRepairedByPublicPersist", true, "transactionId", failure.TransactionID))
	})
	t.Run("C12-authority-diverged", func(t *testing.T) {
		h, peer, _ := fixture.Coordinated(t)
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
		peer.Invoke(t, "workflow.submit", p.Object("activationId", command.Get("activationId"), "commandToken", command.Get("executionToken"), "evidence", j.Arr(p.Object("kind", "assumptions-recorded", "refs", []string{"artifact:independent-concurrent-evidence"}))))
		before := fixture.Authority(t, peer.Root, command)
		persist := peer.Count("workflow.persist")
		_, err = h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
		peer.Assert(t, "C12", err != nil && bytes.Equal(before, fixture.Authority(t, peer.Root, command)) && persist == peer.Count("workflow.persist"), p.Object("divergenceRefused", err != nil, "transactionId", failure.TransactionID))
	})
	for _, id := range []string{"C15-identity", "C15-null-corrupt"} {
		t.Run(id, func(t *testing.T) {
			h, peer, state := fixture.Coordinated(t)
			command := fixture.BeginSkill(t, h)
			state.Before = func(op string, _ j.Value) error {
				if op == "Publish:artifacts" {
					return syscall.EIO
				}
				return nil
			}
			_, err := h.IngestProviderOutput(ctx, completion(command))
			var failure *workflow.PublicationError
			if !errors.As(err, &failure) {
				t.Fatal(err)
			}
			state.Before = nil
			if id == "C15-identity" {
				fixture.Plan(t, h, "start", p.Object("title", "Different owned plan", "workItem", "different-owned-plan"))
			} else {
				if err := os.WriteFile(filepath.Join(peer.Root, ".aios/planning/active.json"), []byte("{broken"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			planBefore, err := os.ReadFile(filepath.Join(peer.Root, ".aios/planning/active.json"))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
			if err != nil {
				t.Fatal(err)
			}
			value, _ := j.Parse(raw)
			planAfter, err := os.ReadFile(filepath.Join(peer.Root, ".aios/planning/active.json"))
			if err != nil {
				t.Fatal(err)
			}
			peer.Assert(t, id, p.S(value.Get("planEvidence").Get("status")) == "not-matched" && bytes.Equal(planBefore, planAfter), value)
		})
	}
	t.Run("C17-C18-uncertain-launch", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		before := fixture.Authority(t, peer.Root, command)
		persist := peer.Count("workflow.persist")
		state.After = func(op string, v j.Value) error {
			if op == "SaveJournal" && p.S(v.Get("child").Get("state")) == "spawning" {
				return syscall.EIO
			}
			return nil
		}
		_, err := h.IngestProviderOutput(ctx, completion(command))
		var failure *workflow.PublicationError
		if !errors.As(err, &failure) {
			t.Fatal(err)
		}
		state.After = nil
		_, recoverErr := h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
		_, ingestErr := h.IngestProviderOutput(ctx, completion(command))
		unchanged := recoverErr != nil && ingestErr != nil && persist == peer.Count("workflow.persist") && bytes.Equal(before, fixture.Authority(t, peer.Root, command))
		peer.Assert(t, "C17", unchanged, p.Object("spawningWithoutIdentityBlocks", true, "transactionId", failure.TransactionID))
		peer.Assert(t, "C18-conservative-unknown-identity", unchanged, p.Object("signalsSent", 0, "PIDReuseRuntimeProof", false, "strongSettlementAccepted", false))
	})
}

func TestSetupOnlyNativeFilesystemCases(t *testing.T) {
	ctx := context.Background()
	t.Run("AIOS serializes evidence writes so one Command token cannot advance twice", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		var nested error
		triggered := false
		state.Before = func(op string, v j.Value) error {
			if !triggered && op == "SaveJournal" && p.S(v.Get("operation")) == "hosted-evidence" {
				triggered = true
				_, nested = h.IngestProviderOutput(ctx, completion(command))
			}
			return nil
		}
		outer, err := h.IngestProviderOutput(ctx, completion(command))
		if err != nil {
			t.Fatal(err)
		}
		value, _ := j.Parse(outer.Result)
		var coded interface{ Code() string }
		peer.Assert(t, "SDK-FS-token-race", p.S(value.Get("outcome")) == "blocked" && errors.As(nested, &coded) && coded.Code() == "AIOS_REX_STORE_BUSY", p.Object("outer", value, "nestedBusy", errors.As(nested, &coded)))
		stored := peer.Invoke(t, "workflow.find", p.Object("activationId", command.Get("activationId")))
		peer.Assert(t, "SDK-FS-token-race-evidence", len(stored.Get("workflow").Get("currentActivation").Get("evidence").Items) == 1 && p.S(stored.Get("command").Get("executionToken")) != p.S(command.Get("executionToken")), stored)
	})
	t.Run("AIOS reports plan evidence mirror failures without hiding committed Rex state", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		state.Before = func(op string, _ j.Value) error {
			if op == "PublishPlanImage" {
				return &os.PathError{Op: "rename", Path: filepath.Join(peer.Root, ".aios/planning/active.json"), Err: syscall.EIO}
			}
			return nil
		}
		accepted, err := h.IngestProviderOutput(ctx, completion(command))
		if err != nil {
			t.Fatal(err)
		}
		value, _ := j.Parse(accepted.Result)
		stored := peer.Invoke(t, "workflow.find", p.Object("activationId", command.Get("activationId")))
		peer.Assert(t, "SDK-FS-mirror", p.S(value.Get("outcome")) == "blocked" && p.S(value.Get("planEvidence").Get("status")) == "failed" && p.S(value.Get("planEvidence").Get("error").Get("code")) == "EIO" && len(stored.Get("workflow").Get("currentActivation").Get("evidence").Items) == 1, p.Object("result", value, "authority", stored))
	})
	t.Run("C20-cooperative-cross-process-writers", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		triggered := false
		var nested j.Value
		state.Before = func(op string, v j.Value) error {
			if !triggered && op == "SaveJournal" && p.S(v.Get("operation")) == "hosted-evidence" {
				triggered = true
				cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCooperativeWriterHelper$")
				cmd.Env = append(os.Environ(),
					"AIOS_TEST_COOP_WRITER=1",
					"AIOS_TEST_COOP_ROOT="+peer.Root,
					"AIOS_TEST_COOP_REPO="+peer.RepoRoot,
					"AIOS_TEST_COOP_ACTIVATION="+p.S(command.Get("activationId")),
					"AIOS_TEST_COOP_TOKEN="+p.S(command.Get("executionToken")),
				)
				out, _ := cmd.CombinedOutput()
				for _, line := range bytes.Split(out, []byte("\n")) {
					line = bytes.TrimSpace(line)
					if bytes.HasPrefix(line, []byte("{")) {
						if parsed, parseErr := j.Parse(line); parseErr == nil {
							nested = parsed
						}
					}
				}
			}
			return nil
		}
		accepted, err := h.IngestProviderOutput(ctx, completion(command))
		if err != nil {
			t.Fatal(err)
		}
		peer.Assert(t, "C20", accepted.Ingested && !nested.Get("accepted").Truthy() && p.S(nested.Get("code")) == "AIOS_REX_STORE_BUSY", nested)
	})
}

func TestCooperativeWriterHelper(t *testing.T) {
	if os.Getenv("AIOS_TEST_COOP_WRITER") != "1" {
		return
	}
	h, err := workflow.Default(os.Getenv("AIOS_TEST_COOP_ROOT"), os.Getenv("AIOS_TEST_COOP_REPO"))
	if err != nil {
		os.Stdout.Write(append(p.Bytes(p.Object("accepted", false, "message", err.Error()), 0), '\n'))
		return
	}
	params := p.Object(
		"activationId", os.Getenv("AIOS_TEST_COOP_ACTIVATION"),
		"commandToken", os.Getenv("AIOS_TEST_COOP_TOKEN"),
		"evidence", j.Arr(p.Object("kind", "non-goals-recorded", "refs", []string{"artifact:cooperative-writer"})),
	)
	_, err = h.Plan(context.Background(), workflow.PlanOperation{Kind: "capability-evidence", Parameters: p.Bytes(params, 0)})
	if err == nil {
		os.Stdout.Write(append(p.Bytes(p.Object("accepted", true), 0), '\n'))
		return
	}
	code := ""
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		code = coded.Code()
	}
	os.Stdout.Write(append(p.Bytes(p.Object("accepted", false, "code", code, "message", err.Error()), 0), '\n'))
}
