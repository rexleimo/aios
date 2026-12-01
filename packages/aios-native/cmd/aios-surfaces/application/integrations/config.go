package integrations

import (
	"context"
	"fmt"
	"strings"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

type Files interface {
	Snapshot(context.Context, string) (c.Snapshot, error)
	Write(context.Context, string, []byte) error
	WriteLedger(context.Context, string, []byte) error
}
type Service struct {
	Files Files
	HTTP  HTTP
	Clock c.Clock
}
type ConfigRequest struct {
	Client, Scope, FilePath, LedgerPath, Namespace string
	Integration                                    *v.Value
	DryRun                                         bool
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock.Now()
	}
	return time.Now()
}
func Desired(client string, integration *v.Value) *v.Value {
	if client == "pi" {
		return v.NewObject(v.Field("url", integration.Get("mcp").Get("url").Clone()), v.Field("lifecycle", v.NewString("lazy")))
	}
	return v.NewObject(v.Field("type", v.NewString("http")), v.Field("url", integration.Get("mcp").Get("url").Clone()))
}
func plain(value *v.Value) *v.Value {
	if !object(value) {
		return v.NewObject()
	}
	return value
}
func (s *Service) ReadLedger(ctx context.Context, file, vendor string) (*v.Value, error) {
	snapshot, err := s.Files.Snapshot(ctx, file)
	if err != nil {
		return nil, err
	}
	if !snapshot.Exists {
		return EmptyLedger(vendor), nil
	}
	return DecodeLedger(vendor, snapshot.Raw), nil
}
func (s *Service) RegisterConfig(ctx context.Context, r ConfigRequest, ledger *v.Value) (*v.Value, error) {
	result := v.NewObject(v.Field("client", v.NewString(r.Client)))
	snapshot, err := s.Files.Snapshot(ctx, r.FilePath)
	if err != nil {
		return nil, err
	}
	parsed := v.NewObject()
	if snapshot.Exists {
		parsed, err = v.Parse([]byte(strings.TrimPrefix(text16.DecodeUTF8(snapshot.Raw), "\ufeff")))
		if err != nil {
			result.Set("status", v.NewString("failed"))
			result.Set("reason", v.NewString("config-parse-failed: "+err.Error()))
			result.Set("configPath", v.NewString(r.FilePath))
			return result, nil
		}
		parsed = plain(parsed)
	}
	namespace := r.Namespace
	if namespace == "" {
		namespace = "mcpServers"
	}
	bucket := plain(parsed.Get(namespace))
	name := r.Integration.Get("mcp").Get("serverName").Text
	actual := NormalizeEndpoint(bucket.Get(name))
	if actual.Kind == v.Null {
		actual = nil
	}
	desired := Desired(r.Client, r.Integration)
	fingerprint := Fingerprint(actual)
	record := ledger.Get("entries").Get(r.Client)
	finish := func(status, reason string) *v.Value {
		result.Set("status", v.NewString(status))
		if reason != "" {
			result.Set("reason", v.NewString(reason))
		}
		result.Set("configPath", v.NewString(r.FilePath))
		return result
	}
	if actual != nil && Fingerprint(actual) == Fingerprint(desired) && record.Get("fingerprint").CoerceString() == string(fingerprint) {
		result = finish("already-registered", "")
		result.Set("fingerprint", v.NewString(string(fingerprint)))
		return result, nil
	}
	if actual != nil && record != nil && record.Get("fingerprint").CoerceString() != string(fingerprint) {
		return finish("conflict", "entry-changed-after-aios-registration"), nil
	}
	if actual != nil && record == nil {
		return finish("external", "entry-present-but-not-written-by-aios"), nil
	}
	if r.DryRun {
		result = finish("planned", "")
		result.Set("invocation", v.NewString("write "+r.FilePath))
		return result, nil
	}
	nextEntry := desired.Clone()
	existing := plain(bucket.Get(name))
	for _, key := range existing.Keys() {
		nextEntry.Set(key, existing.Get(key).Clone())
	}
	for _, key := range desired.Keys() {
		nextEntry.Set(key, desired.Get(key).Clone())
	}
	bucket.Set(name, nextEntry)
	parsed.Set(namespace, bucket)
	raw, err := parsed.Encode("  ", false)
	if err != nil {
		return nil, err
	}
	raw = append(raw, '\n')
	if snapshot.Exists && string(snapshot.Raw) != string(raw) {
		stamp := s.now().UTC().Format("20060102-150405")
		if err := s.Files.Write(ctx, r.FilePath+".bak-"+stamp, snapshot.Raw); err != nil {
			return nil, err
		}
	}
	if !snapshot.Exists || string(snapshot.Raw) != string(raw) {
		if err := s.Files.Write(ctx, r.FilePath, raw); err != nil {
			return nil, err
		}
	}
	readback, err := s.Files.Snapshot(ctx, r.FilePath)
	if err != nil {
		return nil, err
	}
	document, err := v.Parse([]byte(strings.TrimPrefix(text16.DecodeUTF8(readback.Raw), "\ufeff")))
	if err != nil || Fingerprint(NormalizeEndpoint(plain(document.Get(namespace)).Get(name))) != Fingerprint(desired) {
		return finish("failed", "post-write-readback-mismatch"), nil
	}
	result = finish("registered", "")
	result.Set("fingerprint", v.NewString(string(Fingerprint(desired))))
	result.Set("createdAt", v.NewString(s.now().UTC().Format("2006-01-02T15:04:05.000Z")))
	return result, nil
}

// AddConfig executes the canonical config-transport slice of addIntegration.
// Skill and CLI transports compose separately; the probe remains after durable
// client/ledger effects and never rolls them back on endpoint failure.
func (s *Service) AddConfig(ctx context.Context, r ConfigRequest) (*v.Value, error) {
	if s.Files == nil || s.HTTP == nil {
		return nil, fmt.Errorf("integration filesystem and HTTP transport are required")
	}
	integration, err := NormalizeEntry(r.Integration.Get("id").Text, r.Integration)
	if err != nil {
		return nil, err
	}
	r.Integration = integration
	ledger, err := s.ReadLedger(ctx, r.LedgerPath, integration.Get("id").Text)
	if err != nil {
		return nil, err
	}
	registration, err := s.RegisterConfig(ctx, r, ledger)
	if err != nil {
		return nil, err
	}
	report := v.NewObject(v.Field("vendor", integration.Get("id").Clone()), v.Field("displayName", integration.Get("displayName").Clone()), v.Field("serverName", integration.Get("mcp").Get("serverName").Clone()), v.Field("dryRun", v.NewBool(r.DryRun)), v.Field("scope", v.NewString(r.Scope)), v.Field("skills", &v.Value{Kind: v.Null}), v.Field("mcp", v.NewArray(registration)), v.Field("probe", &v.Value{Kind: v.Null}), v.Field("ledgerPath", v.NewString("")))
	if !r.DryRun {
		if registration.Get("status").Text == "registered" {
			now := v.NewString(s.now().UTC().Format("2006-01-02T15:04:05.000Z"))
			ledger.Get("entries").Set(r.Client, v.NewObject(v.Field("client", v.NewString(r.Client)), v.Field("serverName", integration.Get("mcp").Get("serverName").Clone()), v.Field("url", integration.Get("mcp").Get("url").Clone()), v.Field("transport", v.NewString("config")), v.Field("scope", v.NewString(r.Scope)), v.Field("configPath", v.NewString(r.FilePath)), v.Field("fingerprint", registration.Get("fingerprint").Clone()), v.Field("createdAt", registration.Get("createdAt").Clone()), v.Field("lastVerifiedAt", now)))
		}
		raw, err := ledger.Encode("  ", false)
		if err != nil {
			return nil, err
		}
		if err = s.Files.WriteLedger(ctx, r.LedgerPath, append(raw, '\n')); err != nil {
			return nil, err
		}
		report.Set("ledgerPath", v.NewString(r.LedgerPath))
	}
	probe, err := s.Probe(ctx, integration)
	if err != nil {
		return report, err
	}
	report.Set("probe", probe)
	return v.NewObject(v.Field("ok", v.NewBool(probe.Get("status").Text == "verified")), v.Field("report", report)), nil
}
