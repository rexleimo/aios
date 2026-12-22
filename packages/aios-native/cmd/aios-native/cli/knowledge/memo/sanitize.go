package memo

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
)

// runSanitize forwards JS callers to the single Go ingress sanitizer. It reads
// UTF-8 text from stdin and emits a JSON envelope for both accept and refusal.
func runSanitize(config Config, args []string) error {
	allowEmpty := false
	target := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--allow-empty":
			allowEmpty = true
		case strings.HasPrefix(arg, "--target="):
			target = strings.TrimSpace(strings.TrimPrefix(arg, "--target="))
		case arg == "--target":
			if i+1 >= len(args) {
				return usage("--target requires a value")
			}
			i++
			target = strings.TrimSpace(args[i])
		case arg == "--json":
			// JSON is always emitted for thin forwarding.
		default:
			return usage("Unknown sanitize option: " + arg)
		}
	}
	input := config.Input
	if input == nil {
		input = os.Stdin
	}
	raw, err := io.ReadAll(input)
	if err != nil {
		return err
	}
	result, sanitizeErr := safety.SanitizeIngress(string(raw), safety.Options{AllowEmpty: allowEmpty, Target: target, TargetPresent: target != ""})
	if sanitizeErr != nil {
		id, reason := "", sanitizeErr.Error()
		var refusal *safety.Refusal
		if errors.As(sanitizeErr, &refusal) {
			id, reason = refusal.ID, refusal.Reason
		}
		_ = writeSanitizeJSON(config.Output, map[string]any{
			"ok": false, "code": "AIOS_MEMO_UNSAFE_CONTENT", "id": id, "reason": reason, "detail": sanitizeErr.Error(),
		})
		return sanitizeErr
	}
	redactions := result.Redactions
	if redactions == nil {
		redactions = []safety.Redaction{}
	}
	return writeSanitizeJSON(config.Output, map[string]any{
		"ok": true, "id": "ok", "reason": "", "text": result.Text, "redactions": redactions,
	})
}

func writeSanitizeJSON(w io.Writer, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, string(encoded)+"\n")
	return err
}
