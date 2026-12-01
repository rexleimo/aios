// Package clients owns confirmed external-client updates. External package
// managers perform updates; discovery, revision and recovery policy stay in Go.
package clients

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"sync"
	"time"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

type Error struct {
	Code, Message, Output string
	LockRetained          bool
}

func (e *Error) Error() string          { return e.Message }
func fault(code, message string) *Error { return &Error{Code: code, Message: message} }

type Command struct {
	File  string   `json:"file"`
	Args  []string `json:"args"`
	Shell bool     `json:"shell"`
}
type Output struct {
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
}
type Limits struct {
	Timeout   time.Duration
	MaxBuffer int
}

var ProbeLimits = Limits{2500 * time.Millisecond, 16384}
var UpdateLimits = Limits{120000 * time.Millisecond, 262144}

type Inspector interface {
	Inspect(context.Context, string) (*v.Value, error)
}
type Runner interface {
	Run(context.Context, Command, Limits) (Output, error)
}
type Locker interface {
	Acquire(context.Context) error
	Release(context.Context) error
}
type Manager struct {
	IDs       []string
	Inspector Inspector
	Runner    Runner
	Lock      Locker
	mu        sync.Mutex
	active    bool
}

func (m *Manager) validateID(id string) error {
	for _, known := range m.IDs {
		if id == known {
			return nil
		}
	}
	return fault("INVALID_CLIENT", "Client must be a declared client ID.")
}
func (m *Manager) Inventory(ctx context.Context) (*v.Value, error) {
	result := v.NewArray()
	for _, id := range m.IDs {
		client, err := m.Inspector.Inspect(ctx, id)
		if err != nil {
			return nil, err
		}
		result.Items = append(result.Items, client)
	}
	return result, nil
}
func (m *Manager) PreviewUpdate(ctx context.Context, id string) (*v.Value, error) {
	if err := m.validateID(id); err != nil {
		return nil, err
	}
	client, err := m.Inspector.Inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	return PreviewOf(client), nil
}
func PreviewOf(client *v.Value) *v.Value {
	command := client.Get("update").Get("command")
	if command == nil {
		command = &v.Value{Kind: v.Null}
	}
	source := client.Get("source")
	evidence := v.NewArray()
	if executable := client.Get("executable"); executable.Truthy() {
		evidence.Items = append(evidence.Items, executable.Clone())
		evidence.Items = append(evidence.Items, source.Get("evidence").Items...)
	}
	return v.NewObject(v.Field("client", client.Get("id").Clone()), v.Field("supported", v.NewBool(command.Kind != v.Null)), v.Field("reason", client.Get("update").Get("reason").Clone()), v.Field("source", source.Clone()), v.Field("evidence", evidence), v.Field("revision", client.Get("revision").Clone()), v.Field("evidenceHash", v.NewString(Hash(v.NewObject(v.Field("executable", client.Get("executable")), v.Field("source", source))))), v.Field("command", command.Clone()), v.Field("requiresConfirmation", v.NewBool(true)), v.Field("version", client.Get("version").Clone()))
}

var revisionPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (m *Manager) validateRequest(request *v.Value) (string, error) {
	if request == nil || request.Kind != v.Object {
		return "", fault("INVALID_REQUEST", "Expected a client update request object.")
	}
	for _, key := range request.Keys() {
		if key != "client" && key != "confirm" && key != "expectedRevision" {
			return "", fault("INVALID_REQUEST", "Unknown update request field.")
		}
	}
	id := request.Get("client")
	if id == nil || id.Kind != v.String {
		return "", fault("INVALID_CLIENT", "Client must be a declared client ID.")
	}
	if err := m.validateID(id.Text); err != nil {
		return "", err
	}
	confirm := request.Get("confirm")
	if confirm == nil || confirm.Kind != v.Boolean || !confirm.Bool {
		return "", fault("CONFIRM_REQUIRED", "An explicit boolean confirm:true is required.")
	}
	revision := request.Get("expectedRevision")
	if revision == nil || revision.Kind != v.String || !revisionPattern.MatchString(revision.Text) {
		return "", fault("REVISION_REQUIRED", "The exact preview revision is required.")
	}
	return id.Text, nil
}
func (m *Manager) UpdateConfirmed(ctx context.Context, request *v.Value) (result *v.Value, err error) {
	id, err := m.validateRequest(request)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if m.active {
		m.mu.Unlock()
		return nil, fault("CLIENTS_LOCKED", "A client update is already in progress.")
	}
	m.active = true
	m.mu.Unlock()
	locked, attempted, verified := false, false, false
	defer func() {
		m.mu.Lock()
		m.active = false
		m.mu.Unlock()
		if locked && (!attempted || verified) {
			if releaseErr := m.Lock.Release(context.WithoutCancel(ctx)); releaseErr != nil {
				result = nil
				err = &Error{Code: "LOCK_RELEASE_FAILED", Message: "Client update lock could not be released. Inspect before retrying.", LockRetained: true}
			}
		}
	}()
	if m.Lock == nil || m.Lock.Acquire(ctx) != nil {
		return nil, fault("CLIENTS_LOCKED", "Cannot acquire the client update lock; no update was started.")
	}
	locked = true
	before, err := m.Inspector.Inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	if text(before, "revision") != text(request, "expectedRevision") {
		return nil, fault("STALE_REVISION", "Client installation changed since preview. Request a new preview.")
	}
	preview := PreviewOf(before)
	if !preview.Get("supported").Bool {
		return nil, fault("UPDATE_UNSUPPORTED", text(preview, "reason"))
	}
	ready, err := m.Inspector.Inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	if text(ready, "revision") != text(before, "revision") {
		return nil, fault("STALE_REVISION", "Client evidence changed before launch.")
	}
	command, err := DecodeCommand(preview.Get("command"))
	if err != nil {
		return nil, err
	}
	attempted = true
	output, err := m.Runner.Run(ctx, command, UpdateLimits)
	if err != nil {
		detail := ""
		if typed, ok := err.(*Error); ok {
			detail = typed.Output
		}
		return nil, &Error{Code: "UPDATE_FAILED", Message: "Update failed or timed out; installation may be partially changed. Lock retained for inspection.", Output: detail, LockRetained: true}
	}
	after, err := m.Inspector.Inspect(ctx, id)
	if err != nil {
		return nil, err
	}
	if !after.Get("installed").Truthy() || !after.Get("update").Get("supported").Truthy() || text(after.Get("source"), "kind") != text(before.Get("source"), "kind") || text(after.Get("source"), "prefix") != text(before.Get("source"), "prefix") || text(after.Get("source"), "packageName") != text(before.Get("source"), "packageName") {
		return nil, &Error{Code: "READBACK_FAILED", Message: "Update completed but installation readback could not be verified. Lock retained for inspection.", LockRetained: true}
	}
	verified = true
	return v.NewObject(v.Field("client", v.NewString(id)), v.Field("command", preview.Get("command").Clone()), v.Field("before", before), v.Field("after", after), v.Field("changed", v.NewBool(text(before, "version") != text(after, "version"))), v.Field("output", v.NewObject(v.Field("stdout", v.NewString(output.Stdout)), v.Field("stderr", v.NewString(output.Stderr))))), nil
}
func Hash(value *v.Value) string {
	raw, _ := value.Encode("", false)
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}
func text(value *v.Value, key string) string {
	item := value.Get(key)
	if item == nil || item.Kind == v.Null {
		return ""
	}
	return item.CoerceString()
}
func DecodeCommand(value *v.Value) (Command, error) {
	if value == nil || value.Kind != v.Object || value.Get("file") == nil || value.Get("file").Kind != v.String || value.Get("args") == nil || value.Get("args").Kind != v.Array {
		return Command{}, fmt.Errorf("invalid native client command")
	}
	command := Command{File: value.Get("file").Text, Args: []string{}}
	for _, arg := range value.Get("args").Items {
		if arg == nil || arg.Kind != v.String {
			return Command{}, fmt.Errorf("invalid native client argument")
		}
		command.Args = append(command.Args, arg.Text)
	}
	return command, nil
}
