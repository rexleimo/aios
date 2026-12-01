package surface

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/surface/fsidentity"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var routerSignature = []string{"name: aios-workflow-router", "Route tasks to appropriate superpowers workflows.", "superpowers:brainstorming", "superpowers:verification-before-completion"}

func signature(content string) bool {
	for _, fragment := range routerSignature {
		if !strings.Contains(content, fragment) {
			return false
		}
	}
	return true
}
func exactMetadata(raw []byte) bool {
	v, err := j.Parse(raw)
	if err != nil || v.Kind != j.Object {
		return false
	}
	keys := v.Keys()
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"catalogSource", "client", "generatedAt", "installMode", "kind", "managedBy", "relativeSkillPath", "schemaVersion", "scope", "skillName"}) {
		return false
	}
	return v.Get("schemaVersion").Kind == j.Number && v.Get("schemaVersion").Num == 1 && p.S(v.Get("managedBy")) == "aios" && p.S(v.Get("kind")) == "installed-skill" && p.S(v.Get("skillName")) == "aios-workflow-router" && p.S(v.Get("relativeSkillPath")) == "aios-workflow-router" && p.Includes("codex|claude|gemini|opencode|hermes|grok", p.S(v.Get("client"))) && p.S(v.Get("scope")) == "global" && p.S(v.Get("installMode")) == "copy" && p.S(v.Get("catalogSource")) == "skill-sources/aios-workflow-router" && timestamp(v.Get("generatedAt"))
}
func routerSnapshot(target string) (string, bool, error) {
	items, err := os.ReadDir(target)
	if err != nil {
		return "", false, err
	}
	skill := false
	metadata := false
	for _, item := range items {
		info, e := item.Info()
		if e != nil {
			return "", false, e
		}
		if item.Name() == "SKILL.md" && info.Mode().IsRegular() {
			skill = true
		}
		if item.Name() == ".aios-skill-install.json" && info.Mode().IsRegular() {
			metadata = true
		}
	}
	if !skill {
		return "", false, nil
	}
	raw, err := os.ReadFile(filepath.Join(target, "SKILL.md"))
	if err != nil {
		return "", false, err
	}
	if len(items) == 1 {
		return string(raw), true, nil
	}
	if len(items) != 2 || !metadata {
		return string(raw), false, nil
	}
	meta, err := os.ReadFile(filepath.Join(target, ".aios-skill-install.json"))
	return string(raw), err == nil && exactMetadata(meta), err
}
func reconcileRouter(paths paths, dry bool) j.Value {
	target := filepath.Join(paths.agents, "skills", "aios-workflow-router")
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return report("already-converged")
	}
	if err != nil {
		return conflict(target, "legacy-router-inspection-failed", true)
	}
	if !info.IsDir() {
		return conflict(target, "legacy-router-is-not-a-directory", false)
	}
	initial, err := fsidentity.Read(target)
	if err != nil {
		return conflict(target, "legacy-router-inspection-failed", true)
	}
	content, recognized, err := routerSnapshot(target)
	if err != nil {
		return conflict(target, "legacy-router-inspection-failed", true)
	}
	if !signature(content) {
		if strings.Contains(content, "superpowers:") {
			return conflict(target, "unrecognized-superpowers-router", false)
		}
		return report("already-converged")
	}
	if !recognized {
		return conflict(target, "legacy-router-contains-unrecognized-files", false)
	}
	final, err := fsidentity.Read(target)
	if err != nil {
		return conflict(target, "legacy-router-inspection-failed", true)
	}
	if !p.Equal(identityValue(initial), identityValue(final)) {
		return conflict(target, "legacy-router-changed-before-removal", false)
	}
	content, recognized, err = routerSnapshot(target)
	if err != nil {
		return conflict(target, "legacy-router-inspection-failed", true)
	}
	if !recognized || !signature(content) {
		return conflict(target, "legacy-router-changed-before-removal", false)
	}
	if dry {
		return removed(target, true)
	}
	if err = os.RemoveAll(target); err != nil {
		return conflict(target, "legacy-router-removal-failed", true)
	}
	return removed(target, false)
}
