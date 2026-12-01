package subcmd

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/application/candidates"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/recall"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const supersedeScanLimit = 5000

func parseSupersedeFlags(argv []string) (float64, bool, bool, error) {
	threshold := recall.DefaultSupersedeThreshold
	apply := false
	jsonOut := false
	for i := 1; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			break
		}
		if arg == "--apply" {
			apply = true
			continue
		}
		if arg == "--json" {
			jsonOut = true
			continue
		}
		if arg == "--threshold" || strings.HasPrefix(arg, "--threshold=") {
			var raw string
			if strings.HasPrefix(arg, "--threshold=") {
				raw = strings.TrimPrefix(arg, "--threshold=")
			} else {
				if i+1 >= len(argv) {
					return 0, false, false, Usage("--threshold requires a value")
				}
				i++
				raw = argv[i]
			}
			v, err := strconv.ParseFloat(Trim(raw), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1 {
				return 0, false, false, Usage("--threshold must be a number greater than 0 and at most 1")
			}
			threshold = v
			continue
		}
	}
	return threshold, apply, jsonOut, nil
}

func describeProposal(p recall.Proposal) string {
	lines := []string{
		fmt.Sprintf("keep  %s  %s", text16.JSString(p.Keep.EventID), text16.JSString(p.Keep.Text)),
	}
	for _, target := range p.Supersedes {
		lines = append(lines, fmt.Sprintf("  retire %s  (%.2f)  %s",
			text16.JSString(target.EventID), target.Similarity, text16.JSString(target.Text)))
	}
	return strings.Join(lines, "\n")
}

// Supersede executes `aios memo supersede [--threshold N] [--apply] [--json]`.
func Supersede(c *Context, argv []string) error {
	threshold, apply, jsonOut, err := parseSupersedeFlags(argv)
	if err != nil {
		return err
	}
	storage, err := c.Storage()
	if err != nil {
		return err
	}
	events, err := recall.ListMemoEvents(c.Ctx, c.Store, storage, recall.Options{
		Space: c.Space,
		Limit: supersedeScanLimit,
	})
	if err != nil {
		return err
	}
	proposals, err := recall.ProposeSupersedes(events, recall.ProposalOptions{
		Threshold:    &threshold,
		ICUDirectory: c.Store.LookupEnv("AIOS_ICU_LIBRARY_DIR"),
	})
	if err != nil {
		return err
	}
	if len(proposals) == 0 {
		if jsonOut {
			return c.PrintJSON(map[string]any{"proposals": []any{}, "applied": 0})
		}
		c.Log("No superseded facts detected.")
		return nil
	}
	if !apply {
		if jsonOut {
			return c.PrintJSON(map[string]any{"proposals": proposals, "applied": 0})
		}
		for _, p := range proposals {
			c.Log(describeProposal(p))
		}
		c.Log("")
		c.Log(fmt.Sprintf("%d proposal(s). Re-run with --apply to write them.", len(proposals)))
		return nil
	}
	applied := make([]string, 0, len(proposals))
	for _, p := range proposals {
		ids := make([]string, 0, 1+len(p.Supersedes))
		if keepID := Trim(text16.JSString(p.Keep.EventID)); keepID != "" {
			ids = append(ids, keepID)
		}
		for _, target := range p.Supersedes {
			if targetID := Trim(text16.JSString(target.EventID)); targetID != "" {
				ids = append(ids, targetID)
			}
		}
		rec, err := c.Store.Append(c.Ctx, map[string]any{
			"storage":    storage,
			"space":      c.Space,
			"text":       text16.JSString(p.Keep.Text),
			"supersedes": ids,
		})
		if err != nil {
			return err
		}
		applied = append(applied, EventString(rec, "eventId"))
	}
	if jsonOut {
		return c.PrintJSON(map[string]any{"proposals": proposals, "applied": len(applied), "eventIds": applied})
	}
	for _, p := range proposals {
		c.Log(describeProposal(p))
	}
	c.Log("")
	word := "entries"
	if len(proposals) == 1 {
		word = "entry"
	}
	c.Log(fmt.Sprintf("Applied %d supersede %s.", len(proposals), word))
	return nil
}

type candidateArgs struct {
	action      string
	candidateID string
	reason      string
	status      string
	json        bool
	includeText bool
}

func parseCandidateArgs(argv []string) candidateArgs {
	out := candidateArgs{}
	if len(argv) < 2 {
		return out
	}
	out.action = text16.RootLower(Trim(argv[1]))
	tokens := argv[2:]
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		switch {
		case tok == "--json":
			out.json = true
		case tok == "--include-text":
			out.includeText = true
		case tok == "--status":
			if i+1 < len(tokens) {
				i++
				out.status = Trim(tokens[i])
			}
		case strings.HasPrefix(tok, "--status="):
			out.status = Trim(strings.TrimPrefix(tok, "--status="))
		case tok == "--reason":
			parts := []string{}
			for i+1 < len(tokens) && !strings.HasPrefix(tokens[i+1], "--") {
				i++
				parts = append(parts, tokens[i])
			}
			out.reason = Trim(strings.Join(parts, " "))
		case strings.HasPrefix(tok, "--reason="):
			out.reason = Trim(strings.TrimPrefix(tok, "--reason="))
		case !strings.HasPrefix(tok, "--") && out.candidateID == "":
			out.candidateID = tok
		}
	}
	return out
}

func wrapCandidateError(err error) error {
	if err == nil {
		return nil
	}
	var ce *candidates.Error
	if errors.As(err, &ce) {
		return &Error{Code: ce.Code, Message: ce.Message}
	}
	return err
}

// Candidate executes `aios memo candidate <list|inspect|promote|reject|expire> ...`.
func Candidate(c *Context, argv []string) error {
	args := parseCandidateArgs(argv)
	storage, err := c.Storage()
	if err != nil {
		return err
	}
	svc := candidates.New(c.Store, c.Store)
	switch args.action {
	case "list":
		items, err := svc.ListMetadata(c.Ctx, candidates.Query{
			Storage:     storage,
			Space:       c.Space,
			Status:      args.status,
			IncludeText: args.includeText,
		})
		if err != nil {
			return wrapCandidateError(err)
		}
		if args.json {
			return c.PrintJSON(items)
		}
		if len(items) == 0 {
			c.Log("(none)")
			return nil
		}
		for _, item := range items {
			hash := item.SourceHash
			if len(hash) > 12 {
				hash = hash[:12]
			}
			c.Log(fmt.Sprintf("%s\t%s\t%s\t%s", item.Status, item.SourceType, item.CandidateID, hash))
		}
		return nil

	case "inspect":
		if args.candidateID == "" {
			return Usage("memo candidate inspect requires candidate id")
		}
		item, err := svc.Inspect(c.Ctx, candidates.DecisionInput{
			Storage:         storage,
			Space:           c.Space,
			CandidateID:     args.candidateID,
			RuntimeIdentity: c.RuntimeIdentity,
		})
		if err != nil {
			return wrapCandidateError(err)
		}
		if item == nil {
			return Usage("candidate not found: " + args.candidateID)
		}
		if args.json {
			return c.PrintJSON(item)
		}
		fields := store.Fields(item)
		c.Log(fmt.Sprintf("%s [%s]", EventString(fields, "candidateId"), EventString(fields, "status")))
		c.Log(EventString(fields, "text"))
		return nil

	case "promote", "reject", "expire":
		if args.candidateID == "" {
			return Usage("memo candidate " + args.action + " requires candidate id")
		}
		result, err := svc.Decide(c.Ctx, args.action, candidates.DecisionInput{
			Storage:         storage,
			Space:           c.Space,
			CandidateID:     args.candidateID,
			Reason:          args.reason,
			RuntimeIdentity: c.RuntimeIdentity,
		})
		if err != nil {
			return wrapCandidateError(err)
		}
		if args.json {
			if err := c.PrintJSON(result); err != nil {
				return err
			}
		} else {
			c.Log(fmt.Sprintf("%s %s %s", result.Receipt.Decision, args.action, args.candidateID))
			c.Log("  Receipt: " + result.Receipt.ReceiptRef)
			c.Log("  Reason: " + result.Receipt.ReasonCode)
		}
		if !result.OK {
			return &Error{
				Code:    "AIOS_MEMO_CANDIDATE_DENIED",
				Message: fmt.Sprintf("candidate %s denied: %s", args.action, result.Receipt.ReasonCode),
			}
		}
		return nil

	default:
		return Usage("Usage: memo candidate <list|inspect|promote|reject|expire> ...")
	}
}

// Useful executes `aios memo useful <eventId...>`.
func Useful(c *Context, argv []string) error {
	jsonOut := false
	ids := []string{}
	for _, token := range argv[1:] {
		if token == "--json" {
			jsonOut = true
			continue
		}
		for _, part := range strings.Split(token, ",") {
			if id := Trim(part); id != "" {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return Usage("Usage: memo useful <eventId> [moreEventIds...]")
	}
	result := recall.RecordFeedback(c.Ctx, c.Store, recall.FeedbackInput{
		EventIDs: ids,
		Signal:   "useful",
	})
	if result.Status != "recorded" {
		detail := result.Status
		if result.Reason != "" {
			detail += " (" + result.Reason + ")"
		}
		return Usage("memo useful failed: " + detail)
	}
	if jsonOut {
		return c.PrintJSON(result)
	}
	c.SafePrint(fmt.Sprintf("Recorded useful marks for %d event(s).", result.Recorded))
	return nil
}
