package skills

import (
	"fmt"
	"os"
	"path/filepath"

	v "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/configuration/values"
)

// ProjectScopeRefusal preserves the source's actionable refusal classification.
type ProjectScopeRefusal struct{ Message string }

func (e *ProjectScopeRefusal) Error() string { return e.Message }
func (e *ProjectScopeRefusal) Name() string  { return "ProjectScopeRefusal" }
func (e *ProjectScopeRefusal) Refusal() bool { return true }
func projectScopeAllowed(root, project string) error {
	if samePath(root, project) {
		return &ProjectScopeRefusal{fmt.Sprintf("[err] project scope resolved to the AIOS runtime root (%s); run from your project directory or pass --project-root <path>; to install AIOS's own skills here use: node %s", root, filepath.Join(root, "scripts/sync-skills.mjs"))}
	}
	raw, err := os.ReadFile(filepath.Join(project, "package.json"))
	if err != nil {
		return nil
	}
	pkg, err := v.Parse(raw)
	if err != nil {
		return nil
	}
	name := pkg.Get("name")
	if name == nil || name.Kind != v.String || name.Text != "aios-scripts" {
		return nil
	}
	if _, err = os.Stat(filepath.Join(project, "scripts/sync-skills.mjs")); err == nil {
		return &ProjectScopeRefusal{fmt.Sprintf("[err] %s is an AIOS source checkout; its skills are owned by sync-skills: run: node scripts/sync-skills.mjs", project)}
	}
	return nil
}
