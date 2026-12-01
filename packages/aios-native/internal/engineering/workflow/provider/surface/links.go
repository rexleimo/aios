package surface

import (
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"os"
	"path/filepath"
)

type projection struct {
	target, source string
	skill          bool
}

func reconcileLink(config Config, ledgerPath string, item projection) j.Value {
	target, source := item.target, item.source
	initial := inspectLink(target)
	if initial.kind == "absent" {
		l := readLedger(ledgerPath)
		if l.kind == "absent" {
			return report("already-converged")
		}
		if l.kind == "error" {
			return conflict(target, "ownership-ledger-inspection-failed", true)
		}
		if l.kind != "valid" {
			return conflict(target, "unproven-legacy-superpowers-projection", false)
		}
		if len(entries(l.value, target)) == 0 {
			return report("already-converged")
		}
		if owned(l.value, target, source, p.Of(nil)).Nullish() {
			return conflict(target, "ownership-ledger-does-not-match-missing-projection", false)
		}
		if config.DryRun {
			return report("would-recover")
		}
		if err := removeEntries(ledgerPath, l.value, target); err != nil {
			return conflict(target, "ownership-ledger-update-failed", true)
		}
		return report("already-converged")
	}
	if initial.kind == "error" {
		return conflict(target, "projection-inspection-failed", true)
	}
	if initial.kind != "link" {
		return conflict(target, "projection-is-not-a-symlink", false)
	}
	resolved := initial.target
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(target), resolved)
	}
	_, statErr := os.Stat(resolved)
	if os.IsNotExist(statErr) {
		if !config.AdoptLegacySuperpowers {
			v := report("inert-dangling-legacy-projection")
			v.Set("inert", j.Arr(j.Str(target)))
			return v
		}
		if !sameLink(initial, inspectLink(target)) {
			return conflict(target, "projection-changed-before-removal", false)
		}
		if config.DryRun {
			return removed(target, true)
		}
		if err := os.Remove(target); err != nil {
			return conflict(target, "projection-unlink-failed", true)
		}
		l := readLedger(ledgerPath)
		if l.kind == "valid" && len(entries(l.value, target)) > 0 {
			if err := removeEntries(ledgerPath, l.value, target); err != nil {
				v := conflict(target, "ownership-ledger-update-failed", true)
				v.Set("removed", j.Arr(j.Str(target)))
				return v
			}
		}
		return removed(target, false)
	}
	l := readLedger(ledgerPath)
	if l.kind == "error" {
		return conflict(target, "ownership-ledger-inspection-failed", true)
	}
	if l.kind == "invalid" {
		return conflict(target, "unproven-legacy-superpowers-projection", false)
	}
	entry := p.Of(nil)
	if l.kind == "valid" {
		entry = owned(l.value, target, source, initial.identity)
	}
	if entry.Nullish() {
		if !config.AdoptLegacySuperpowers {
			return conflict(target, "unproven-legacy-superpowers-projection", false)
		}
		if initial.target != source {
			return conflict(target, "legacy-projection-target-is-not-managed-source", false)
		}
		if l.kind != "absent" && l.kind != "valid" {
			return conflict(target, "ownership-ledger-inspection-failed", true)
		}
		if l.kind == "absent" {
			l = ledger{"valid", p.Object("schemaVersion", 1, "entries", j.Arr())}
		}
		if len(entries(l.value, target)) > 0 {
			return conflict(target, "ownership-ledger-does-not-match-projection", false)
		}
		status := inspectSource(source, item.skill)
		if status == "error" {
			return conflict(target, "source-inspection-failed", true)
		}
		if status != "directory" {
			return conflict(target, "ownership-ledger-source-is-unavailable", false)
		}
		if !sameLink(initial, inspectLink(target)) {
			return conflict(target, "projection-changed-before-adoption", false)
		}
		entry = newEntry(target, source, initial.identity)
		l.value.Set("entries", j.Arr(append(p.List(l.value.Get("entries")), entry)...))
		if !config.DryRun {
			if err := writeLedger(ledgerPath, l.value); err != nil {
				return conflict(target, "ownership-ledger-update-failed", true)
			}
		}
	}
	if entry.Nullish() || initial.target != p.S(entry.Get("linkTarget")) {
		return conflict(target, "ownership-ledger-does-not-match-projection", false)
	}
	status := inspectSource(source, item.skill)
	if status == "error" {
		return conflict(target, "source-inspection-failed", true)
	}
	if status != "directory" {
		return conflict(target, "ownership-ledger-source-is-unavailable", false)
	}
	if !sameLink(initial, inspectLink(target)) {
		return conflict(target, "projection-changed-before-removal", false)
	}
	if config.DryRun {
		return removed(target, true)
	}
	if err := os.Remove(target); err != nil {
		return conflict(target, "projection-unlink-failed", true)
	}
	if err := removeEntries(ledgerPath, l.value, target); err != nil {
		v := conflict(target, "ownership-ledger-update-failed", true)
		v.Set("removed", j.Arr(j.Str(target)))
		return v
	}
	return removed(target, false)
}
