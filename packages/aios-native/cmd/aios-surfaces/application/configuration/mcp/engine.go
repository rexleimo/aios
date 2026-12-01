package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type Files interface {
	c.FileStore
	Acquire(context.Context, []string) (func() error, error)
	SaveLedger(context.Context, c.Snapshot, []byte) (bool, error)
	RestoreChecked(context.Context, c.Snapshot, c.Snapshot) (bool, error)
}
type Request struct {
	Action, Client, Scope, Name, File, LedgerDir, BackupDir, ExpectedRevision string
	Entry, Targets                                                            *v.Value
	DryRun, Adopt, Restore, Force, BrowserRuntime                             bool
}
type Engine struct {
	Documents         *c.Service
	Files             Files
	Now               func() time.Time
	BeforeLedgerWrite func(context.Context, string) error
}

func failure(status, reason string) *v.Value {
	return obj(field("status", str(status)), field("reason", str(reason)))
}
func merge(into, from *v.Value) *v.Value {
	for _, member := range from.Members {
		into.Set(member.Key, member.Value)
	}
	return into
}
func (e *Engine) revision(ctx context.Context, files []string) (string, error) {
	h := sha256.New()
	for _, file := range files {
		snapshot, err := e.Files.Snapshot(ctx, file)
		if err != nil {
			return "", err
		}
		value := &v.Value{Kind: v.Null}
		if snapshot.Exists {
			value = str(base64.StdEncoding.EncodeToString(snapshot.Raw))
		}
		raw, err := v.NewArray(str(file), value).Encode("", false)
		if err != nil {
			return "", err
		}
		h.Write(raw)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func (e *Engine) Apply(ctx context.Context, r Request) (result *v.Value) {
	ledgerFile, _ := filepath.Abs(filepath.Join(r.LedgerDir, r.Client+".json"))
	configFile, err := filepath.Abs(r.File)
	if err != nil {
		return failure("rejected", "transaction-failed")
	}
	r.File = configFile
	files := []string{configFile, ledgerFile}
	sort.Strings(files)
	if !r.DryRun {
		release, err := e.Files.Acquire(ctx, files)
		if err != nil {
			reason := "transaction-failed"
			if err.Error() == "transaction-busy" {
				reason = err.Error()
			}
			return failure("rejected", reason)
		}
		defer func() {
			if err := release(); err != nil {
				result = failure("rejected", "transaction-lock-release-failed")
			}
		}()
	}
	revision, err := e.revision(ctx, files)
	if err != nil {
		return failure("rejected", "transaction-failed")
	}
	if r.ExpectedRevision != "" && r.ExpectedRevision != revision {
		return failure("stale-preview", "preview-revision-changed")
	}
	check := func(ctx context.Context) (bool, error) {
		current, err := e.revision(ctx, files)
		return current == revision, err
	}
	result = e.apply(ctx, r, ledgerFile, check)
	if r.DryRun {
		if matched, err := check(ctx); err != nil || !matched {
			return failure("stale-preview", "preview-revision-changed")
		}
		result.Set("revision", str(revision))
	}
	return result
}
func (e *Engine) apply(ctx context.Context, r Request, ledgerFile string, check func(context.Context) (bool, error)) *v.Value {
	allowed := EntryClass(r.Client, r.Name, r.BrowserRuntime)
	if r.Action != "remove" && !allowed.Get("ok").Truthy() {
		result := merge(failure("rejected", text(allowed, "reason")), allowed)
		result.Set("clientId", str(r.Client))
		result.Set("scope", str(r.Scope))
		result.Set("serverName", str(r.Name))
		return result
	}
	normalized := Normalize(r.Client, r.Entry)
	if r.Action != "remove" && !normalized.Get("ok").Truthy() {
		result := failure("rejected", text(normalized, "reason"))
		for _, key := range []string{"field", "conflictFrom"} {
			if value := normalized.Get(key); value != nil {
				result.Set(key, value)
			}
		}
		return result
	}
	desired := normalized.Get("entry")
	if r.Action == "remove" {
		desired = nil
	}
	snapshot, err := e.Files.Snapshot(ctx, ledgerFile)
	if err != nil {
		return failure("rejected", "ledger-unavailable")
	}
	ledger := DecodeLedger(r.Client, snapshot)
	landing, err := e.Documents.Catalog.Resolve(r.Client, r.Scope, r.Targets)
	if err != nil {
		return failure("rejected", "landing-unresolved: "+err.Error())
	}
	entries, original, status, err := e.Documents.ReadServers(ctx, landing, r.File)
	if err != nil {
		result := failure(status, err.Error())
		result.Set("clientId", str(r.Client))
		result.Set("scope", str(r.Scope))
		result.Set("format", str(landing.Format))
		result.Set("entryPath", str(landing.EntryPath))
		return result
	}
	actual := entries.Get(r.Name)
	record := ledger.Entries.Get(r.Scope + "/" + r.Name)
	verdict := Classify(actual, desired, record)
	if matched, err := check(ctx); err != nil || !matched {
		return failure("stale-preview", "preview-revision-changed")
	}
	if ledger.Corrupt != "" {
		status := "rejected"
		if actual.Truthy() && !r.Adopt {
			status = "refused-external"
		}
		result := failure(status, "ledger-invalid")
		result.Set("classification", verdict)
		return result
	}
	ownership := text(verdict, "status")
	finish := func(result *v.Value) *v.Value {
		result.Set("classification", verdict)
		result.Set("serverName", str(r.Name))
		return result
	}
	if r.Action == "remove" && ownership == "absent" {
		return finish(obj(field("status", str("not-found"))))
	}
	if ownership == "external" && !r.Adopt {
		message := "这个条目不是 AIOS 写的。要控制台接管它，需要显式 adopt；接管之前不写不删。"
		if r.Action == "remove" {
			message = "这个条目从未归 AIOS，删除前必须显式接管（adopt）。force 只覆盖「登记后被改过」那一种。"
		}
		return finish(obj(field("status", str("refused-external")), field("reason", str("not-owned-by-aios")), field("nextAction", str("adopt")), field("message", str(message))))
	}
	if ownership == "kept-differs" && (r.Action == "remove" && !r.Force || r.Action != "remove" && !r.Restore && !r.Adopt) {
		result := failure("kept-differs", "entry-changed-after-aios-registration")
		message := "用户（或别的工具）改过这个条目。默认只显示、不覆盖：要按 AIOS 形状恢复需显式 restore，要认下现状需 adopt。"
		if r.Action == "remove" {
			message = "条目在 AIOS 登记后被改过，默认不删：要删需要人工确认 force。"
		} else {
			result.Set("nextAction", str("adopt"))
		}
		result.Set("message", str(message))
		return finish(result)
	}
	if ownership == "conflict" && !r.Restore {
		return finish(failure("conflict", "entry-exists-differs"))
	}
	if r.Adopt && !r.Restore && r.Action != "remove" && (ownership == "external" || ownership == "kept-differs") && !r.DryRun {
		owned := e.record(r, landing, actual, record, nil, "adopted")
		ledger.Entries.Set(r.Scope+"/"+r.Name, owned)
		if err := e.save(ctx, ledger); err != nil {
			return finish(failure("rejected", "ledger-unavailable"))
		}
		return obj(field("status", str("adopted")), field("classification", Classify(actual, desired, owned)), field("record", owned), field("wrote", v.NewBool(false)), field("serverName", str(r.Name)))
	}
	if r.Action != "remove" {
		gate := c.AssertEntryAllowed(landing, desired)
		if !gate.OK {
			return finish(obj(field("status", str("rejected")), field("reason", str(gate.Reason)), field("unknownFields", array(gate.UnknownFields)), field("missingFields", array(gate.MissingFields))))
		}
	}
	edit := c.Edit{Action: "upsert", ServerName: r.Name, Entry: desired, Mode: "insert"}
	if r.Action == "remove" {
		edit.Action = "remove"
		if record != nil {
			edit.DropEmptyBucket = record.Get("bucketCreated").Truthy() && !r.DryRun
			edit.DropRootKeys = stringsOf(record.Get("rootKeysCreated"))
			edit.RootKeyValues = record.Get("rootKeyValues")
		}
	} else if r.Restore && (ownership == "conflict" || ownership == "kept-differs") {
		edit.Mode = "upsert"
	}
	plan, err := e.Documents.PlanServerEdits(ctx, c.PlanRequest{ClientID: r.Client, Scope: r.Scope, FilePath: r.File, Shape: &landing.Shape, Edits: []c.Edit{edit}, Targets: r.Targets})
	if err != nil {
		return finish(failure("rejected", err.Error()))
	}
	if plan.Status == "rejected" {
		return finish(failure("rejected", plan.Reason))
	}
	if r.DryRun {
		result := obj(field("status", str(plan.Status)), field("dryRun", v.NewBool(true)), field("renamed", normalized.Get("renamed")))
		return finish(result)
	}
	if !plan.Changed {
		note := ""
		if record != nil {
			record.Set("lastVerifiedAt", str(e.now()))
			ledger.Entries.Set(r.Scope+"/"+r.Name, record)
			if err := e.save(ctx, ledger); err != nil {
				note = "ledger-verify-touch-failed: " + err.Error()
			}
		}
		return finish(obj(field("status", str("unchanged")), field("ledgerNote", str(note))))
	}
	commit, err := e.Documents.WriteChecked(ctx, c.CommitRequest{Original: original, Text: []byte(plan.Text), BackupDir: r.BackupDir, CheckRevision: check})
	if err != nil {
		return finish(failure("rejected", "transaction-failed"))
	}
	if !commit.Written {
		return failure("stale-preview", "config-or-ledger-changed")
	}
	if r.Action == "remove" {
		ledger.Entries.Delete(r.Scope + "/" + r.Name)
	} else {
		record = e.record(r, landing, desired, record, &plan, "aios")
		ledger.Entries.Set(r.Scope+"/"+r.Name, record)
	}
	if err := e.save(ctx, ledger); err != nil {
		rollback := failure("rejected", "ledger-unavailable")
		rollback.Set("backupPath", str(commit.BackupPath))
		rollback.Set("serverName", str(r.Name))
		current, readError := e.Files.Snapshot(ctx, r.File)
		sum := sha256.Sum256(current.Raw)
		reason := "config-changed-after-commit"
		restored := false
		if readError != nil {
			reason = "rollback-io-failed"
		} else if current.Exists && hex.EncodeToString(sum[:]) == commit.CommittedFingerprint {
			restored, err = e.Files.RestoreChecked(ctx, current, original)
			if err != nil {
				reason = "rollback-io-failed"
			}
		}
		if restored {
			kind := "removed-created-file"
			if original.Exists {
				kind = "restored-from-backup"
			}
			rollback.Set("rolledBack", str(kind))
			rollback.Set("message", str("Ledger save failed; config rolled back."))
		} else {
			rollback.Set("rolledBack", str("rollback-incomplete"))
			rollback.Set("recovery", obj(field("reason", str(reason)), field("configPath", str(r.File)), field("backupPath", str(commit.BackupPath))))
			rollback.Set("message", str("Ledger save failed; rollback incomplete. Preserve the current config and inspect the recovery paths."))
		}
		return rollback
	}
	if r.Action == "remove" {
		return finish(obj(field("status", str("uninstalled")), field("backupPath", str(commit.BackupPath)), field("released", v.NewBool(record != nil)), field("residue", str(plan.RemovalResidue)), field("droppedRootKeys", array(plan.DroppedRootKeys))))
	}
	result := obj(field("status", str("installed")), field("classification", Classify(desired, desired, record)), field("entryClass", allowed.Get("entryClass")), field("record", record), field("backupPath", str(commit.BackupPath)), field("createdBucket", v.NewBool(plan.CreatedBucket)), field("createdRootKeys", array(plan.CreatedRootKeys)), field("renamed", normalized.Get("renamed")), field("serverName", str(r.Name)))
	if r.Restore {
		result.Set("status", str("restored"))
		if edit.Mode == "upsert" {
			result.Delete("createdBucket")
		}
	}
	return result
}
func (e *Engine) now() string {
	now := time.Now()
	if e.Now != nil {
		now = e.Now()
	}
	return now.UTC().Format("2006-01-02T15:04:05.000Z")
}
func (e *Engine) record(r Request, landing c.Landing, entry, previous *v.Value, plan *c.EditPlan, origin string) *v.Value {
	now := e.now()
	created := now
	bucket := false
	keys := []string{}
	rootValues := obj()
	for _, key := range landing.RequiresRootKeys {
		rootValues.Set(key.Path, key.CreateWith.Clone())
	}
	if previous != nil {
		if text(previous, "createdAt") != "" {
			created = text(previous, "createdAt")
		}
		bucket = previous.Get("bucketCreated").Truthy()
		keys = stringsOf(previous.Get("rootKeysCreated"))
		if value := previous.Get("rootKeyValues"); value != nil {
			merge(rootValues, value)
		}
	}
	if plan != nil {
		bucket = bucket || plan.CreatedBucket
		for _, key := range plan.CreatedRootKeys {
			found := false
			for _, old := range keys {
				found = found || old == key
			}
			if !found {
				keys = append(keys, key)
			}
		}
	}
	return obj(field("scope", str(r.Scope)), field("serverName", str(r.Name)), field("origin", str(origin)), field("fingerprint", str(Fingerprint(entry))), field("configPath", str(r.File)), field("entryPath", str(landing.EntryPath)), field("format", str(landing.Format)), field("bucketCreated", v.NewBool(bucket)), field("rootKeysCreated", array(keys)), field("rootKeyValues", rootValues), field("createdAt", str(created)), field("lastVerifiedAt", str(now)), field("note", str("")))
}
func (e *Engine) save(ctx context.Context, ledger Ledger) error {
	if e.BeforeLedgerWrite != nil {
		if err := e.BeforeLedgerWrite(ctx, ledger.Original.Path); err != nil {
			return err
		}
	}
	raw, err := ledger.Encode()
	if err != nil {
		return err
	}
	written, err := e.Files.SaveLedger(ctx, ledger.Original, raw)
	if err != nil {
		return err
	}
	if !written {
		return fmt.Errorf("MCP_LEDGER_CHANGED")
	}
	return nil
}
func SameSnapshot(left, right c.Snapshot) bool {
	return left.Exists == right.Exists && (!left.Exists || bytes.Equal(left.Raw, right.Raw))
}
