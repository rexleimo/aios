package codemap

import (
	"context"
	"path/filepath"
	"strings"

	c "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

func (s *Service) targetPath(root string, target TargetDeclaration) string {
	home := s.Homes[target.ClientKey]
	if home == "" {
		switch target.ClientKey {
		case "claude":
			return filepath.Join(root, ".mcp.json")
		case "gemini":
			return filepath.Join(root, ".gemini", "settings.json")
		}
		return ""
	}
	return filepath.Join(home, filepath.FromSlash(target.Relative))
}
func (s *Service) inject(ctx context.Context, root, file string, target TargetDeclaration, dryRun bool) (string, string, error) {
	scope := "home"
	if filepath.Clean(file) == filepath.Clean(root) || strings.HasPrefix(filepath.Clean(file), filepath.Clean(root)+string(filepath.Separator)) {
		scope = "project"
	}
	landing, err := s.Documents.Catalog.Resolve(target.ClientKey, scope, nil)
	if err != nil {
		return "", "", err
	}
	entries, snapshot, status, err := s.Documents.ReadServers(ctx, landing, file)
	if err != nil {
		return "error", landing.Format + " parse failed: " + err.Error(), nil
	}
	_ = status
	current := entries.Get("code-review-graph")
	desired := v.NewObject(v.Field("command", v.NewString("uvx")), v.Field("args", v.NewArray(v.NewString("code-review-graph"), v.NewString("serve"))))
	if target.ClientKey == "pi" {
		desired.Set("lifecycle", v.NewString("lazy"))
	} else {
		desired.Set("type", v.NewString("stdio"))
	}
	if target.ClientKey == "opencode" {
		desired = v.NewObject(v.Field("type", v.NewString("local")), v.Field("command", v.NewArray(v.NewString("uvx"), v.NewString("code-review-graph"), v.NewString("serve"))), v.Field("enabled", v.NewBool(true)))
	} else if scope == "project" {
		desired.Set("cwd", v.NewString(root))
	}
	if target.ClientKey == "hermes" {
		desired.Delete("type")
	}
	if target.Format != "codex-toml" && target.ClientKey != "hermes" && target.ClientKey != "pi" && current != nil && current.Kind == v.Object {
		next := current.Clone()
		for _, key := range desired.Keys() {
			next.Set(key, desired.Get(key).Clone())
		}
		desired = next
		if scope != "project" && target.ClientKey != "opencode" {
			desired.Delete("cwd")
		}
	}
	if target.ClientKey == "zcode" {
		desired, err = c.NormalizeBrowserEntry("zcode", desired)
		if err != nil {
			return "", "", err
		}
	}
	if v.Equal(current, desired) {
		return "unchanged", "", nil
	}
	mode := "insert"
	if current != nil {
		mode = "replace"
	}
	plan, err := s.Documents.PlanServerEdits(ctx, c.PlanRequest{ClientID: target.ClientKey, Scope: scope, FilePath: file, Edits: []c.Edit{{Action: "upsert", Mode: mode, ServerName: "code-review-graph", Entry: desired}}})
	if err != nil {
		return "", "", err
	}
	if plan.Status != "planned" && plan.Status != "unchanged" {
		return "error", plan.Reason, nil
	}
	if dryRun {
		return "planned", "", nil
	}
	commit, err := s.Documents.WriteChecked(ctx, c.CommitRequest{Original: plan.Original, Text: []byte(plan.Text)})
	if err != nil {
		return "", "", err
	}
	if !commit.Written {
		return "error", "config-changed-before-write", nil
	}
	if snapshot.Exists {
		return "updated", "", nil
	}
	return "created", "", nil
}
