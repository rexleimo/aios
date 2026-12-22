package subcmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/care/safety"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
)

const (
	personaTemplate = "# AIOS Persona Baseline\n\n" +
		"- Identity: pragmatic AI engineering partner\n" +
		"- Primary objective: deliver safe, verifiable, high-leverage outcomes\n" +
		"- Response style: concise, direct, evidence-first\n\n" +
		"## Constraints\n" +
		"- Do not hide risk; surface blockers and assumptions explicitly.\n" +
		"- Preserve user intent and repository conventions.\n" +
		"- Prefer reproducible commands and checkpoints over speculation.\n"

	userProfileTemplate = "# AIOS User Profile Memory\n\n" +
		"- Preferred language: zh-CN + technical English terms\n" +
		"- Delivery preference: executable implementation first, then concise review\n" +
		"- Collaboration style: direct, pragmatic, no fluff\n\n" +
		"## Stable Preferences\n" +
		"- Keep changes auditable and test-backed when possible.\n" +
		"- Prioritize workflows that improve long-running harness reliability.\n"
)

type layerSpec struct {
	displayName string
	filename    string
	envPath     string
	envMaxChars string
	template    string
}

func specForLayer(layer string) layerSpec {
	if layer == "persona" {
		return layerSpec{
			displayName: "persona",
			filename:    "SOUL.md",
			envPath:     "AIOS_PERSONA_PATH",
			envMaxChars: "AIOS_PERSONA_MAX_CHARS",
			template:    personaTemplate,
		}
	}
	return layerSpec{
		displayName: "user profile",
		filename:    "USER.md",
		envPath:     "AIOS_USER_PROFILE_PATH",
		envMaxChars: "AIOS_USER_PROFILE_MAX_CHARS",
		template:    userProfileTemplate,
	}
}

func homeDir() string {
	for _, key := range []string{"HOME", "USERPROFILE"} {
		if v := Trim(os.Getenv(key)); v != "" {
			return v
		}
	}
	home, _ := os.UserHomeDir()
	return home
}

func expandHomePath(raw string) string {
	v := Trim(raw)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "~") {
		abs, err := filepath.Abs(v)
		if err == nil {
			return abs
		}
		return v
	}
	rest := strings.TrimPrefix(v, "~")
	rest = strings.TrimLeft(rest, `/\`)
	home := homeDir()
	if home == "" {
		abs, err := filepath.Abs(rest)
		if err == nil {
			return abs
		}
		return rest
	}
	target := filepath.Join(home, rest)
	abs, err := filepath.Abs(target)
	if err == nil {
		return abs
	}
	return target
}

func resolveLayerPath(spec layerSpec) string {
	if explicit := Trim(os.Getenv(spec.envPath)); explicit != "" {
		return expandHomePath(explicit)
	}
	base := Trim(os.Getenv("AIOS_IDENTITY_HOME"))
	if base != "" {
		base = expandHomePath(base)
	} else {
		base = filepath.Join(homeDir(), ".aios")
		if abs, err := filepath.Abs(base); err == nil {
			base = abs
		}
	}
	return filepath.Join(base, spec.filename)
}

func resolveLayerMaxChars(spec layerSpec) int {
	raw := Trim(os.Getenv(spec.envMaxChars))
	if raw == "" {
		return 2400
	}
	n, ok := ParseInteger(raw)
	if !ok {
		return 2400
	}
	if n < 256 {
		return 256
	}
	if n > 20000 {
		return 20000
	}
	return int(n)
}

// Persona executes `aios memo persona|user <show|set|add|init|path> ...`.
func Persona(c *Context, argv []string) error {
	primary := rootLower(Trim(argv[0]))
	layer := "user"
	if primary == "persona" {
		layer = "persona"
	}
	spec := specForLayer(layer)
	if len(argv) < 2 || Trim(argv[1]) == "" {
		return Usage(fmt.Sprintf("Usage: memo %s <show|set|add|init|path> ...", primary))
	}
	action := rootLower(Trim(argv[1]))
	filePath := resolveLayerPath(spec)

	switch action {
	case "path":
		c.Log(filePath)
		return nil

	case "init":
		if _, err := os.Stat(filePath); err == nil {
			c.Log(spec.displayName + " already exists.")
			c.Log("Path: " + filePath)
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(filePath, []byte(spec.template+"\n"), 0644); err != nil {
			return err
		}
		c.Log(spec.displayName + " initialized.")
		c.Log("Path: " + filePath)
		return nil

	case "show":
		raw, err := os.ReadFile(filePath)
		if os.IsNotExist(err) || Trim(string(raw)) == "" {
			c.Log("(none)")
			return nil
		}
		if err != nil {
			return err
		}
		c.SafePrint(string(raw))
		return nil

	case "set", "add":
		text := Trim(strings.Join(argv[2:], " "))
		if text == "" {
			return Usage(primary + " " + action + " requires text")
		}
		sanitized, sanitizeErr := safety.SanitizeIngress(text, safety.Options{Target: spec.displayName + " memory"})
		if sanitizeErr != nil {
			var refusal *safety.Refusal
			if errors.As(sanitizeErr, &refusal) {
				return &Error{Code: refusal.Code, Message: refusal.Detail}
			}
			return sanitizeErr
		}
		text = sanitized.Text
		next := text
		if action == "add" {
			if raw, err := os.ReadFile(filePath); err == nil {
				if existing := TrimEnd(string(raw)); existing != "" {
					next = existing + "\n\n" + text
				}
			}
		}
		maxChars := resolveLayerMaxChars(spec)
		length := store.LengthUTF16(next)
		if length > maxChars {
			return &Error{
				Code:    "AIOS_MEMO_LAYER_LIMIT",
				Message: fmt.Sprintf("%s exceeds capacity (%d/%d chars)", spec.displayName, length, maxChars),
			}
		}
		if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(filePath, []byte(TrimEnd(next)+"\n"), 0644); err != nil {
			return err
		}
		verb := "updated"
		if action == "add" {
			verb = "appended"
		}
		c.Log(fmt.Sprintf("%s memory %s.", spec.displayName, verb))
		c.Log("Path: " + filePath)
		c.Log(fmt.Sprintf("Usage: %d/%d chars", length, maxChars))
		if receipt := safety.FormatRedactionReceipt(sanitized.Redactions); receipt != "" {
			c.Log(receipt)
		}
		return nil

	default:
		return Usage("Unknown " + primary + " action: " + argv[1])
	}
}
