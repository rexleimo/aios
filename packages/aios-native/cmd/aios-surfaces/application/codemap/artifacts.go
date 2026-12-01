package codemap

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const begin = "<!-- AIOS CODEMAP BEGIN -->"
const end = "<!-- AIOS CODEMAP END -->"

func (s *Service) instructions(ctx context.Context, root string, selected map[string]bool, dryRun bool) error {
	for _, target := range s.Declarations.InstructionFiles {
		enabled := false
		for _, client := range target.ClientKeys {
			enabled = enabled || selected[client]
		}
		if !enabled {
			continue
		}
		file := filepath.Join(root, target.FileName)
		exists := s.Files.Exists(file)
		raw := []byte{}
		var err error
		if exists {
			raw, err = s.Files.Read(ctx, file)
			if err != nil {
				return err
			}
		}
		previous := string(raw)
		section := begin + "\n" + s.Declarations.Section + "\n" + end
		next := section + "\n"
		action := "created"
		if exists {
			left, right := strings.Index(previous, begin), strings.Index(previous, end)
			if left >= 0 && right >= 0 {
				next = previous[:left] + section + previous[right+len(end):]
				action = "updated"
				if strings.ReplaceAll(next, "\r\n", "\n") == strings.ReplaceAll(previous, "\r\n", "\n") {
					s.log("OK   codemap %s CRG section unchanged", target.FileName)
					continue
				}
			} else {
				next = strings.TrimRight(previous, "\n") + "\n\n" + section + "\n"
				action = "appended"
			}
		}
		if dryRun {
			switch action {
			case "created":
				s.log("PLAN codemap would create %s with CRG section", file)
			case "updated":
				s.log("PLAN codemap would update %s CRG section", target.FileName)
			default:
				s.log("PLAN codemap would append CRG section to %s", target.FileName)
			}
			continue
		}
		if err = s.Files.Write(ctx, file, []byte(next)); err != nil {
			return err
		}
		if action == "created" {
			s.log("OK   codemap created %s with CRG section", file)
		} else {
			s.log("OK   codemap %s CRG section to %s", action, target.FileName)
		}
	}
	return nil
}
func (s *Service) plugin(ctx context.Context, home string, dryRun bool) error {
	if home == "" {
		return nil
	}
	file := filepath.Join(home, "plugins", "crg-plugin.ts")
	exists := s.Files.Exists(file)
	var raw []byte
	var err error
	if exists {
		raw, err = s.Files.Read(ctx, file)
		if err != nil {
			return err
		}
	}
	if string(raw) == s.Declarations.Plugin {
		s.log("OK   opencode plugin unchanged: %s", file)
		return nil
	}
	if exists && !regexp.MustCompile(`(?i)code-review-graph|AIOS-generated`).Match(raw) {
		s.log("[warn] opencode plugin exists and is not CRG-managed, skipping: %s", file)
		s.log("OK   opencode plugin skipped: %s", file)
		return nil
	}
	if exists && !strings.Contains(string(raw), "export default") {
		s.log("[warn] opencode plugin not loadable by OpenCode 2.x (missing-default): %s", file)
		s.log("[hint] rewriting to the dual-export shape: named export for 1.x + default { id, setup } for 2.x")
	}
	status := "created"
	if exists {
		status = "updated"
	}
	if dryRun {
		status = "planned"
	} else {
		if exists {
			now := time.Now()
			if s.Clock != nil {
				now = s.Clock.Now()
			}
			if err = s.Files.Write(ctx, file+".bak-"+now.UTC().Format("20060102-150405"), raw); err != nil {
				return err
			}
		}
		if err = s.Files.Write(ctx, file, []byte(s.Declarations.Plugin)); err != nil {
			return err
		}
	}
	s.log("OK   opencode plugin %s: %s", status, file)
	return nil
}
