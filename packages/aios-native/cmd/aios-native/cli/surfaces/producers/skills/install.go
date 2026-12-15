package skills

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	directorylink "github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/surfaces/producers/skills/directory-link"

	files "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem/skills"
	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
	l "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/projections/lifecycle"
	app "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/skills"
)

const metadataFile = ".aios-skill-install.json"

type Service struct {
	Root, Project, Home string
	Homes               map[string]string
	Output              io.Writer
	Now                 func() time.Time
}

var clients = []string{"codex", "claude", "gemini", "opencode", "hermes", "grok", "workbuddy", "pi", "zcode", "qoder"}

func (s Service) selected(o l.Options) ([]string, error) {
	if o.Client == "all" || o.Client == "" {
		return clients, nil
	}
	if has(clients, o.Client) {
		return []string{o.Client}, nil
	}
	return nil, fmt.Errorf("unsupported client: %s", o.Client)
}
func (s Service) target(c catalog, client string, o l.Options) (string, error) {
	if o.Scope == "project" {
		root := c.roots[client]
		if root == "" {
			return "", fmt.Errorf("No generated target root configured for surface: %s", client)
		}
		return filepath.Join(s.Project, root), nil
	}
	home := s.Homes[client]
	if home == "" {
		return "", fmt.Errorf("canonical client home unavailable: %s", client)
	}
	return filepath.Join(home, "skills"), nil
}
func (s Service) log(format string, args ...any) {
	if s.Output != nil {
		fmt.Fprintf(s.Output, format+"\n", args...)
	}
}
func (s Service) Install(ctx context.Context, o l.Options) error   { return s.run(ctx, o, false, false) }
func (s Service) Uninstall(ctx context.Context, o l.Options) error { return s.run(ctx, o, true, false) }
func (s Service) Doctor(ctx context.Context, o l.Options) error    { return s.run(ctx, o, false, true) }
func (s Service) run(ctx context.Context, o l.Options, remove, doctor bool) error {
	if o.Scope == "" {
		o.Scope = "global"
	}
	if o.InstallMode == "" {
		o.InstallMode = "copy"
	}
	if o.Scope != "global" && o.Scope != "project" {
		return fmt.Errorf("Unsupported skills scope: %s", o.Scope)
	}
	if o.InstallMode != "copy" && o.InstallMode != "link" {
		return fmt.Errorf("Unsupported install mode: %s", o.InstallMode)
	}
	if o.DryRun && !doctor {
		return nil
	}
	if o.Scope == "project" {
		if err := projectScopeAllowed(s.Root, s.Project); err != nil {
			return err
		}
	}
	c, err := load(ctx, s.Root)
	if err != nil {
		return err
	}
	selected, err := s.selected(o)
	if err != nil {
		return err
	}
	isDefaultSelection := true
	for _, item := range o.Skills {
		if strings.TrimSpace(item) != "" {
			isDefaultSelection = false
			break
		}
	}
	for _, client := range selected {
		targetRoot, err := s.target(c, client, o)
		if err != nil {
			return err
		}
		entries, err := c.selectEntries(client, o.Scope, o.Skills)
		if err != nil {
			return err
		}
		active := entries
		var nonDefault []entry
		if !remove && isDefaultSelection {
			active = make([]entry, 0, len(entries))
			for _, e := range entries {
				if e.isDefault(o.Scope) {
					active = append(active, e)
				} else {
					nonDefault = append(nonDefault, e)
				}
			}
		}
		for _, e := range active {
			if err = ctx.Err(); err != nil {
				return err
			}
			if err = s.one(ctx, c, e, client, targetRoot, o, remove, doctor); err != nil {
				return err
			}
		}
		if !remove && !doctor {
			for _, e := range active {
				if err = s.archiveRenamed(ctx, c, e, client, targetRoot, o); err != nil {
					return err
				}
			}
			for _, e := range nonDefault {
				if err = ctx.Err(); err != nil {
					return err
				}
				if err = s.pruneNonDefault(ctx, c, e, client, targetRoot, o); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func (e entry) metadata(client string, o l.Options, now time.Time) *v.Value {
	return v.NewObject(v.Field("schemaVersion", v.NewNumber(1)), v.Field("managedBy", v.NewString("aios")), v.Field("kind", v.NewString("installed-skill")), v.Field("skillName", v.NewString(e.name)), v.Field("relativeSkillPath", v.NewString(e.relative)), v.Field("client", v.NewString(client)), v.Field("scope", v.NewString(o.Scope)), v.Field("installMode", v.NewString(o.InstallMode)), v.Field("catalogSource", v.NewString("skill-sources/"+e.relative)), v.Field("generatedAt", v.NewString(now.UTC().Format("2006-01-02T15:04:05.000Z"))))
}
func managed(target string, expected *v.Value) (bool, error) {
	raw, err := os.ReadFile(filepath.Join(target, metadataFile))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	meta, err := v.Parse(raw)
	if err != nil {
		return false, err
	}
	for _, key := range []string{"managedBy", "kind", "skillName", "relativeSkillPath", "client", "scope", "catalogSource"} {
		if !v.Equal(meta.Get(key), expected.Get(key)) {
			return false, nil
		}
	}
	return true, nil
}
func materialize(ctx context.Context, e entry, client string) (app.Tree, error) {
	store := files.Store{}
	tree, err := store.ReadTree(ctx, e.source)
	if err != nil {
		return nil, err
	}
	for name := range tree {
		if name == "clients" || strings.HasPrefix(name, "clients/") {
			delete(tree, name)
		}
	}
	overlay := filepath.Join(e.source, "clients", client)
	if _, err = os.Stat(overlay); err == nil {
		items, err := store.ReadTree(ctx, overlay)
		if err != nil {
			return nil, err
		}
		for name, item := range items {
			tree[name] = item
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if item, ok := tree["SKILL.md"]; ok {
		item.Raw = []byte(app.StripFrontmatter(string(item.Raw)))
		tree["SKILL.md"] = item
	}
	return tree, nil
}
func equal(left, right app.Tree) bool {
	delete(left, metadataFile)
	if len(left) != len(right) {
		return false
	}
	for name, a := range left {
		b, ok := right[name]
		if !ok || a.Directory != b.Directory || a.Link != b.Link || !bytes.Equal(a.Raw, b.Raw) {
			return false
		}
	}
	return true
}
func (s Service) inspectTargetOwnership(c catalog, e entry, client, target string, o l.Options) (exists, owned, linked, legacyLinked bool, source, generated string, err error) {
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	expected := e.metadata(client, o, now)
	info, err := os.Lstat(target)
	exists = err == nil
	if err != nil && !os.IsNotExist(err) {
		return false, false, false, false, "", "", err
	}
	source, generated, err = e.linkSources(c, s.Root, client)
	if err != nil {
		return false, false, false, false, "", "", err
	}
	if exists && directorylink.IsLink(target) {
		linked = directorylink.Matches(target, source)
		legacyLinked = !samePath(source, generated) && directorylink.Matches(target, generated)
	}
	if exists && info.IsDir() {
		owned, err = managed(target, expected)
		if err != nil {
			return false, false, false, false, "", "", err
		}
	}
	return exists, owned, linked, legacyLinked, source, generated, nil
}
func (s Service) pruneNonDefault(ctx context.Context, c catalog, e entry, client, targetRoot string, o l.Options) error {
	target := filepath.Join(targetRoot, e.name)
	exists, owned, linked, legacyLinked, _, _, err := s.inspectTargetOwnership(c, e, client, target, o)
	if err != nil || !exists {
		return err
	}
	if owned || linked || legacyLinked {
		store := files.Store{}
		if err = store.RemoveTree(ctx, target); err != nil {
			return err
		}
		s.log("[prune] %s non-default skill removed (%s): %s", client, o.Scope, e.name)
	}
	return nil
}
func (s Service) one(ctx context.Context, c catalog, e entry, client, targetRoot string, o l.Options, remove, doctor bool) error {
	store := files.Store{}
	target := filepath.Join(targetRoot, e.name)
	now := time.Now()
	if s.Now != nil {
		now = s.Now()
	}
	expected := e.metadata(client, o, now)
	exists, owned, linked, legacyLinked, source, generated, err := s.inspectTargetOwnership(c, e, client, target, o)
	if err != nil {
		return err
	}
	if remove {
		if owned || linked || legacyLinked {
			if err = store.RemoveTree(ctx, target); err != nil {
				return err
			}
			s.log("[remove] %s managed skill removed (%s): %s", client, o.Scope, e.name)
		} else {
			s.log("[skip] %s skill not managed by this repo: %s", client, e.name)
		}
		return nil
	}
	if doctor {
		if !owned && !linked && !legacyLinked {
			s.log("[warn] %s: %s not installed or not managed by this repo", client, e.name)
			return nil
		}
		if owned {
			tree, err := materialize(ctx, e, client)
			if err != nil {
				return err
			}
			previous, err := store.ReadTree(ctx, target)
			if err != nil {
				return err
			}
			if !equal(previous, tree) {
				s.log("[warn] %s: %s managed copy install drifted from catalog source", client, e.name)
				return nil
			}
		}
		s.log("[ok] %s: %s managed skill install", client, e.name)
		return nil
	}
	if o.InstallMode == "link" {
		if _, err = os.Stat(source); err != nil {
			if source == generated {
				return fmt.Errorf("[err] link mode requires repo-local generated skills for %s; run: node scripts/sync-skills.mjs", e.name)
			}
			return fmt.Errorf("[err] link mode source missing for %s: %s", e.name, source)
		}
	}
	if exists && !owned && !linked && !legacyLinked {
		s.log("[skip] %s skill exists but is unmanaged: %s", client, e.name)
		return nil
	}
	if o.InstallMode == "link" {
		if linked || exists && !o.Force {
			return nil
		}
		if exists {
			if err = store.RemoveTree(ctx, target); err != nil {
				return err
			}
		}
		if err = os.MkdirAll(targetRoot, 0755); err != nil {
			return err
		}
		return directorylink.Create(source, target)
	}
	if (linked || legacyLinked) && !o.Force {
		return nil
	}
	tree, err := materialize(ctx, e, client)
	if err != nil {
		return err
	}
	if owned && !o.Force {
		previous, err := store.ReadTree(ctx, target)
		if err != nil {
			return err
		}
		if equal(previous, tree) {
			return nil
		}
	}
	if exists && o.Force {
		if err = store.RemoveTree(ctx, target); err != nil {
			return err
		}
	}
	// Source copies merge into an owned directory. Preserve its unmentioned files;
	// do not turn refresh into a destructive replace or whole-install rollback.
	if err = copyTree(ctx, target, tree); err != nil {
		return err
	}
	raw, err := expected.Encode("  ", false)
	if err != nil {
		return err
	}
	return store.Write(ctx, filepath.Join(target, metadataFile), raw)
}
