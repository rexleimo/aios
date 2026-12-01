package failures_test

import (
	"bytes"
	"context"
	"errors"
	workflow "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	fixture "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/tests/hostfixture"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

func TestCompletionFamilyAssertions(t *testing.T) {
	ctx := context.Background()
	t.Run("C03-C14-exact-partial-images", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		raw, err := h.EvaluateApply(ctx, workflow.AutoGateRequest{Turn: workflow.DeclaredTurn{Message: "Exact partial mirror images", Client: "opencode", WorkItem: workflow.Optional[workflow.Text]{Present: true, Value: "partial-images"}, ExplicitIntent: workflow.Optional[workflow.Value]{Present: true, Value: []byte(`"grill"`)}}})
		if err != nil {
			t.Fatal(err)
		}
		command, _ := j.Parse(raw.Command)
		keyed := filepath.Join(peer.Root, ".aios/planning/plans/partial-images.json")
		oldKeyed, err := os.ReadFile(keyed)
		if err != nil {
			t.Fatal(err)
		}
		other := filepath.Join(peer.Root, ".aios/planning/plans/other-item.json")
		otherBytes := []byte("owned other-item sentinel\n")
		if err := os.WriteFile(other, otherBytes, 0600); err != nil {
			t.Fatal(err)
		}
		modeTarget := keyed
		mode := os.FileMode(0400)
		if runtime.GOOS != "windows" {
			modeTarget = filepath.Dir(keyed)
			mode = 0500
		}
		if err := os.Chmod(modeTarget, mode); err != nil {
			t.Fatal(err)
		}
		accepted, err := h.IngestProviderOutput(ctx, completion(command))
		restore := os.Chmod(modeTarget, 0700)
		if restore != nil {
			t.Fatal(restore)
		}
		if err != nil {
			t.Fatal(err)
		}
		result, _ := j.Parse(accepted.Result)
		record := journal(t, peer.Root)
		steps := record.Get("planWrites")
		if len(steps.Items) == 0 {
			t.Fatal("real prepared plan image absent")
		}
		active, err := os.ReadFile(filepath.Join(peer.Root, ".aios/planning/active.json"))
		if err != nil {
			t.Fatal(err)
		}
		afterKeyed, err := os.ReadFile(keyed)
		if err != nil {
			t.Fatal(err)
		}
		afterOther, err := os.ReadFile(other)
		if err != nil {
			t.Fatal(err)
		}
		peer.Assert(t, "C03", accepted.Ingested && p.S(result.Get("planEvidence").Get("status")) == "failed" && bytes.Equal(active, append(p.Bytes(steps.Items[0].Get("after"), 2), '\n')) && bytes.Equal(afterKeyed, oldKeyed) && bytes.Equal(afterOther, otherBytes), p.Object("activeExactAfterImage", true, "keyedExactBeforeImage", true, "otherItemUnchanged", true, "actualFilesystemObstruction", true))
		authority := fixture.Authority(t, peer.Root, command)
		advance, persist := peer.Count("workflow.advance"), peer.Count("workflow.persist")
		for i := 0; i < 2; i++ {
			if _, err := h.RecoverProjection(ctx, workflow.TransactionID(p.S(record.Get("transactionId")))); err != nil {
				t.Fatal(err)
			}
		}
		active, err = os.ReadFile(filepath.Join(peer.Root, ".aios/planning/active.json"))
		if err != nil {
			t.Fatal(err)
		}
		afterKeyed, err = os.ReadFile(keyed)
		if err != nil {
			t.Fatal(err)
		}
		afterOther, err = os.ReadFile(other)
		if err != nil {
			t.Fatal(err)
		}
		peer.Assert(t, "C14", bytes.Equal(active, afterKeyed) && bytes.Equal(afterOther, otherBytes) && advance == peer.Count("workflow.advance") && persist == peer.Count("workflow.persist") && bytes.Equal(authority, fixture.Authority(t, peer.Root, command)), p.Object("sameMirrors", true, "onePreparedTransaction", record.Get("transactionId"), "noSecondAdvanceOrPersist", true, "storageRoot", state.Store.Root))
	})
	t.Run("C04-no-duplicate-document-or-ledger", func(t *testing.T) {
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
			t.Fatal(err)
		}
		state.After = nil
		beforeDocs, err := os.ReadDir(filepath.Join(peer.Root, "docs/plans"))
		if err != nil {
			t.Fatal(err)
		}
		beforeRows, err := os.ReadDir(filepath.Join(peer.Root, ".aios/workflow-activations/host-transactions"))
		if err != nil {
			t.Fatal(err)
		}
		first, err := h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
		if err != nil {
			t.Fatal(err)
		}
		second, err := h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
		if err != nil {
			t.Fatal(err)
		}
		afterDocs, err := os.ReadDir(filepath.Join(peer.Root, "docs/plans"))
		if err != nil {
			t.Fatal(err)
		}
		afterRows, err := os.ReadDir(filepath.Join(peer.Root, ".aios/workflow-activations/host-transactions"))
		if err != nil {
			t.Fatal(err)
		}
		a, _ := j.Parse(first)
		b, _ := j.Parse(second)
		peer.Assert(t, "C04-document-ledger", len(beforeDocs) == 1 && len(afterDocs) == 1 && len(beforeRows) == len(afterRows) && p.Equal(a, b), p.Object("documents", len(afterDocs), "journalsBefore", len(beforeRows), "journalsAfter", len(afterRows), "sameResult", p.Equal(a, b)))
	})
	t.Run("C05-fingerprint-and-readable-selection", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		active := fixture.Plan(t, h, "start", p.Object("title", "Retained context identity", "workItem", "retained-context"))
		id := p.S(active.Get("tasks").Items[0].Get("id"))
		target := filepath.Join(peer.Root, "owned.go")
		content := []byte("package owned\n")
		if err := os.WriteFile(target, content, 0600); err != nil {
			t.Fatal(err)
		}
		proposed := fixture.Plan(t, h, "task", p.Object("taskId", id, "targets", []string{"owned.go"}, "proposeContext", true)).Get("proposal")
		state.Before = func(op string, v j.Value) error {
			if op == "Task" && v.Get("contextCandidateConfirmationId").Truthy() {
				return syscall.EIO
			}
			return nil
		}
		_, err := h.Plan(ctx, workflow.PlanOperation{Kind: "task", Parameters: p.Bytes(p.Object("taskId", id, "confirmContextCandidates", true), 0)})
		if err == nil {
			t.Fatal("confirmation barrier did not fire")
		}
		state.Before = nil
		retainedRaw, err := state.Store.ReadContext(id)
		if err != nil {
			t.Fatal(err)
		}
		retained, _ := j.Parse(retainedRaw)
		recovered := fixture.Plan(t, h, "task", p.Object("taskId", id, "confirmContextCandidates", true, "candidateRefs", []string{"unissued.go"})).Get("proposal")
		readable, err := os.ReadFile(target)
		peer.Assert(t, "C05-fingerprint", err == nil && bytes.Equal(readable, content) && p.Equal(proposed.Get("plan"), retained.Get("plan")) && p.Equal(retained.Get("plan"), recovered.Get("plan")) && p.Equal(retained.Get("confirmation").Get("selectedRefs"), recovered.Get("confirmation").Get("selectedRefs")) && p.S(retained.Get("confirmation").Get("confirmationId")) == p.S(recovered.Get("confirmation").Get("confirmationId")), p.Object("fingerprint", recovered.Get("plan"), "sameSelection", recovered.Get("confirmation").Get("selectedRefs"), "readableSHA256", p.Hash(readable)))
	})
	t.Run("C13-sidecar-error-exposes-transaction", func(t *testing.T) {
		h, peer, _ := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		target := filepath.Join(peer.Root, ".rex-harness/artifacts", p.S(command.Get("activationId"))+".json")
		if err := os.MkdirAll(target, 0700); err != nil {
			t.Fatal(err)
		}
		before := fixture.Authority(t, peer.Root, command)
		_, err := h.IngestProviderOutput(ctx, completion(command))
		var failure *workflow.PublicationError
		if !errors.As(err, &failure) || failure.TransactionID == "" {
			t.Fatalf("missing typed recovery handle: %v", err)
		}
		after := fixture.Authority(t, peer.Root, command)
		advance, persist := peer.Count("workflow.advance"), peer.Count("workflow.persist")
		if err := os.Remove(target); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if _, err := h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID)); err != nil {
				t.Fatal(err)
			}
		}
		artifact, err := os.ReadFile(target)
		peer.Assert(t, "C13", err == nil && len(artifact) > 0 && !bytes.Equal(before, after) && bytes.Equal(after, fixture.Authority(t, peer.Root, command)) && advance == peer.Count("workflow.advance") && persist == peer.Count("workflow.persist"), p.Object("transactionId", failure.TransactionID, "acceptedAuthorityPreserved", true, "projectionRetryOnly", true))
	})
	t.Run("C17-C18-conservative-stale-child-metadata", func(t *testing.T) {
		h, peer, state := fixture.Coordinated(t)
		command := fixture.BeginSkill(t, h)
		identity, alive, err := lease.Identity(os.Getpid())
		if err != nil || !alive {
			t.Fatal("current process creation identity unavailable")
		}
		state.After = func(op string, v j.Value) error {
			if op == "SaveJournal" && p.S(v.Get("child").Get("state")) == "spawning" {
				child := v.Get("child")
				child.Set("pid", j.Num(float64(os.Getpid())))
				child.Set("creationIdentity", j.Str("deliberately-mismatched-owned-fixture-identity"))
				v.Set("child", child)
				if err := state.Store.SaveJournal(p.S(v.Get("transactionId")), v); err != nil {
					return err
				}
				return syscall.EIO
			}
			return nil
		}
		_, err = h.IngestProviderOutput(ctx, completion(command))
		var failure *workflow.PublicationError
		if !errors.As(err, &failure) {
			t.Fatal(err)
		}
		state.After = nil
		before := fixture.Authority(t, peer.Root, command)
		start, persist := peer.Count("workflow.start"), peer.Count("workflow.persist")
		_, recoverErr := h.RecoverProjection(ctx, workflow.TransactionID(failure.TransactionID))
		_, startErr := h.StoredCapability(ctx, "start", p.Bytes(p.Object("workItemKey", "new-authority-must-be-blocked", "request", p.Object("explicitIntent", "grill")), 0))
		afterIdentity, afterAlive, identityErr := lease.Identity(os.Getpid())
		peer.Assert(t, "C17-new-authority", recoverErr != nil && startErr != nil && start == peer.Count("workflow.start") && persist == peer.Count("workflow.persist") && bytes.Equal(before, fixture.Authority(t, peer.Root, command)), p.Object("recoveryRefused", true, "newAuthorityStartRefused", true))
		peer.Assert(t, "C18-mismatched-creation-slot", identityErr == nil && afterAlive && afterIdentity == identity, p.Object("sameLiveProcessCreationIdentity", true, "syntheticStaleChildMetadata", true, "actualOSPIDReuseObserved", false, "strongLifetimeAccepted", false))
	})
}
