package handoff

import "strings"

// Render produces the injected markdown view for a claimed packet.
func Render(packet Packet) string {
	if len(packet) == 0 {
		return ""
	}
	lines := []string{}
	if intent := str(packet["intent"]); intent != "" {
		lines = append(lines, "- Intent: "+intent)
	}
	if progress := str(packet["progress"]); progress != "" {
		lines = append(lines, "", progress)
	}
	if items := list(packet["nextActions"]); len(items) > 0 {
		lines = append(lines, "", "Next Actions:")
		for _, item := range items {
			lines = append(lines, "- "+item)
		}
	}
	if items := list(packet["blockers"]); len(items) > 0 {
		lines = append(lines, "", "Blockers:")
		for _, item := range items {
			lines = append(lines, "- "+item)
		}
	}
	if claimedBy := str(packet["claimedBy"]); claimedBy != "" {
		lines = append(lines, "", "- Claimed By: "+claimedBy)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}
