package memo

import (
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/maintenance"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

func (c *command) storageCommand(argv []string) error {
	action := "status"
	if len(argv) > 1 && argv[1] != "" {
		action = text16.RootLower(argv[1])
	}
	rest := []string{}
	if len(argv) > 2 {
		rest = argv[2:]
	}
	if action == "use" {
		target := text16.RootLower(trim(strings.Join(rest, " ")))
		if target == "" {
			return usage("Usage: memo storage use <split|file>")
		}
		result, err := maintenance.Use(c.ctx, c.s, target)
		if err != nil {
			return err
		}
		status, err := maintenance.Status(c.ctx, c.s)
		if err != nil {
			return err
		}
		c.log("Active memo storage: " + status.Active)
		c.log("Migrated records: " + text16.FiniteNumberString(float64(result.Migrated.Events)))
		c.log("Migrated pinned files: " + text16.FiniteNumberString(float64(result.Migrated.Pinned)))
		c.log("Migration source: " + result.Migrated.Source)
		c.log("Rebuilt records: " + text16.FiniteNumberString(float64(result.Manifest.Records)))
		return nil
	}
	if action != "status" && action != "rebuild" && action != "doctor" && action != "repair-locks" {
		secondary := ""
		if len(argv) > 1 {
			secondary = argv[1]
		}
		return usage("Unknown memo storage action: " + secondary)
	}
	status, err := maintenance.Status(c.ctx, c.s)
	if err != nil {
		return err
	}
	if action == "status" {
		c.log("Memo storage status")
		c.log("Active: " + status.Active)
		c.log("Supported: " + strings.Join(status.Supported, ", "))
		for _, entry := range []struct {
			name  string
			count maintenance.Count
		}{{"split", status.Available.Split}, {"file", status.Available.File}} {
			exists := "missing"
			if entry.count.Exists {
				exists = "exists"
			}
			c.log("- " + entry.name + ": " + exists + " records=" + text16.FiniteNumberString(float64(entry.count.Records)))
		}
		return nil
	}
	if action == "rebuild" {
		result, err := maintenance.Rebuild(c.ctx, c.s, status.Active)
		if err != nil {
			return err
		}
		c.log("Full rebuild complete: " + status.Active)
		c.log("Records: " + text16.FiniteNumberString(float64(result.Records)))
		return nil
	}
	report, err := maintenance.Doctor(c.ctx, c.s, maintenance.DoctorOptions{Storage: status.Active, RepairStaleLocks: action == "repair-locks" || contains(rest, "--repair-stale-locks")})
	if err != nil {
		return err
	}
	state := "ok"
	if !report.OK {
		state = "error"
	}
	c.log("Memo storage doctor: " + state)
	for _, check := range report.Checks {
		line := "- " + check.ID + ": " + check.Status
		if check.Detail != "" {
			line += " - " + check.Detail
		}
		c.log(line)
	}
	if !report.OK {
		return &Error{}
	}
	return nil
}
