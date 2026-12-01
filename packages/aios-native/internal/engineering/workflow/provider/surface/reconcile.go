package surface

import (
	"context"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/provider/surface/fsidentity"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/storage/lease"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
	"strings"
)

func retire(paths paths, dry bool) j.Value {
	target := paths.source
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return report("already-converged")
	}
	if err != nil {
		return conflict(target, "legacy-source-inspection-failed", true)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return conflict(target, "legacy-source-is-not-a-directory", false)
	}
	if inspectSource(filepath.Join(target, "skills"), false) != "directory" {
		return conflict(target, "legacy-source-does-not-contain-skills", false)
	}
	initial, err := fsidentity.Read(target)
	if err != nil {
		return conflict(target, "legacy-source-inspection-failed", true)
	}
	recoveryRoot := filepath.Join(paths.aios, "workflow-surfaces", "retired-superpowers")
	recovery := filepath.Join(recoveryRoot, "superpowers-"+strings.NewReplacer(":", "-", ".", "-").Replace(p.Now())+"-"+lease.Token())
	v := report("would-remove")
	v.Set("retired", j.Arr(j.Str(recovery)))
	if dry {
		return v
	}
	final, err := fsidentity.Read(target)
	if err != nil {
		return conflict(target, "legacy-source-inspection-failed", true)
	}
	if !p.Equal(identityValue(initial), identityValue(final)) {
		return conflict(target, "legacy-source-changed-before-retirement", false)
	}
	if err = os.MkdirAll(recoveryRoot, 0700); err == nil {
		err = os.Rename(target, recovery)
	}
	if err != nil {
		return conflict(target, "legacy-source-retirement-failed", true)
	}
	v.Set("status", j.Str("removed"))
	return v
}
func Reconcile(ctx context.Context, config Config) (j.Value, error) {
	if err := ctx.Err(); err != nil {
		return j.Value{}, err
	}
	paths := resolve(config)
	reports := []j.Value{reconcileLink(config, paths.ledger, projection{filepath.Join(paths.agents, "skills", "superpowers"), filepath.Join(paths.source, "skills"), false})}
	native, nativeConflicts := discover(paths, false)
	shared, sharedConflicts := discover(paths, true)
	for _, item := range append(native, shared...) {
		if err := ctx.Err(); err != nil {
			return j.Value{}, err
		}
		reports = append(reports, reconcileLink(config, paths.ledger, item))
	}
	reports = append(reports, reconcileRouter(paths, config.DryRun))
	discoveryConflicts := append(nativeConflicts, sharedConflicts...)
	result := combine(reports, discoveryConflicts)
	if len(p.List(result.Get("conflicts"))) > 0 {
		return result, nil
	}
	managed := map[string]bool{}
	for _, v := range reports {
		for _, key := range []string{"removed", "inert"} {
			for _, target := range p.List(v.Get(key)) {
				managed[p.S(target)] = true
			}
		}
	}
	if found := consumers(paths, managed); len(found) > 0 {
		return combine(reports, found), nil
	}
	reports = append(reports, retire(paths, config.DryRun))
	return combine(reports, discoveryConflicts), nil
}
