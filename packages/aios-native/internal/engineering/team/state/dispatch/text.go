package dispatch

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
)

// Source text generation is inside the post-artifact try block. Its shape
// errors must remain late failures, preserving the initial artifact on disk.
func validateHeadline(run j.Value) error {
	jobs := run.Get("jobRuns")
	if jobs.Kind != j.Array {
		return errors.New("dispatchRun.jobRuns.filter is not a function")
	}
	for _, job := range jobs.Items {
		if job.Nullish() {
			return errors.New("Cannot read properties of null (reading 'status')")
		}
	}
	registry := run.Get("executorRegistry")
	if registry.Nullish() {
		return errors.New("Cannot read properties of undefined or null (reading 'length')")
	}
	length := registry.Get("length")
	if length.Kind == j.Number && length.Num > 0 && registry.Kind != j.Array {
		return errors.New("dispatchRun.executorRegistry.join is not a function")
	}
	if registry.Kind == j.Array {
		for _, item := range registry.Items {
			if !item.Nullish() {
				if err := item.CheckCoercion(); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func Cost(raw j.Value) map[string]any {
	result := map[string]any{}
	for _, name := range []string{"inputTokens", "outputTokens", "totalTokens", "usd"} {
		value := float64(0)
		if n := raw.Get(name); n.Kind == j.Number && !math.IsNaN(n.Num) && !math.IsInf(n.Num, 0) {
			value = math.Max(0, n.Num)
		}
		if name == "usd" {
			value = fixed4(value)
		} else {
			value = math.Floor(value)
		}
		result[name] = value
	}
	if result["totalTokens"].(float64) == 0 {
		result["totalTokens"] = result["inputTokens"].(float64) + result["outputTokens"].(float64)
	}
	return result
}

// ECMAScript toFixed rounds the exact binary value, with ties toward the larger
// nonnegative integer. Go's formatter uses even ties; decimal pre-scaling also
// changes the binary value (for example, 0.03125 and 1.00005).
func fixed4(value float64) float64 {
	if value >= 1e21 {
		return value
	}
	rat := new(big.Rat).SetFloat64(value)
	rat.Mul(rat, big.NewRat(10000, 1))
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(rat.Num(), rat.Denom(), remainder)
	if new(big.Int).Lsh(remainder, 1).Cmp(rat.Denom()) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	text := quotient.String()
	for len(text) < 5 {
		text = "0" + text
	}
	decimal := text[:len(text)-4] + "." + text[len(text)-4:]
	result, _ := strconv.ParseFloat(decimal, 64)
	return result
}
func blockedCount(run j.Value) int {
	count := 0
	for _, job := range array(run.Get("jobRuns")) {
		if job.Get("status").Kind == j.String && job.Get("status").Text == "blocked" {
			count++
		}
	}
	return count
}
func Headline(report j.Value) string {
	run := report.Get("dispatchRun")
	registry := []string{}
	for _, item := range array(run.Get("executorRegistry")) {
		if item.Nullish() {
			registry = append(registry, "")
		} else {
			registry = append(registry, item.JSString())
		}
	}
	executors := "none"
	if len(registry) > 0 {
		executors = strings.Join(registry, ",")
	}
	prefix := fmt.Sprintf("orchestrate %s", Mode(run))
	suffix := fmt.Sprintf("blueprint=%s jobs=%d", report.Get("blueprint").JSString(), len(array(run.Get("jobRuns"))))
	if run.Get("ok").Truthy() {
		return prefix + " ready: " + suffix + " executors=" + executors
	}
	return fmt.Sprintf("%s blocked: %s blocked=%d executors=%s", prefix, suffix, blockedCount(run), executors)
}
func EventText(report j.Value, artifact string) string {
	run := report.Get("dispatchRun")
	text := fmt.Sprintf("%s | task=%s | artifact=%s | finalOutputs=%d", Headline(report), report.Get("taskTitle").JSString(), artifact, len(array(run.Get("finalOutputs"))))
	cost := Cost(run.Get("cost"))
	parts := []string{}
	if n := cost["totalTokens"].(float64); n > 0 {
		parts = append(parts, "tokens="+j.NumberString(n))
	}
	if n := cost["usd"].(float64); n > 0 {
		parts = append(parts, "usd="+j.NumberString(n))
	}
	if cost["inputTokens"].(float64) > 0 || cost["outputTokens"].(float64) > 0 || len(parts) > 0 {
		text += " | cost=" + strings.Join(parts, " ")
	}
	return text
}
func CheckpointSummary(report j.Value) string {
	run := report.Get("dispatchRun")
	label := "blocked"
	if run.Get("ok").Truthy() {
		label = "ready"
	}
	return fmt.Sprintf("Recorded orchestrate %s %s for %s; jobs=%d; blocked=%d.", Mode(run), label, report.Get("taskTitle").JSString(), len(array(run.Get("jobRuns"))), blockedCount(run))
}
func NextActions(report j.Value, artifact string) []string {
	run := report.Get("dispatchRun")
	if !run.Get("ok").Truthy() {
		return []string{"Inspect blocked handoffs in " + artifact, "Resolve merge-gate conflicts before rerunning orchestration"}
	}
	if Mode(run) == "live" {
		return []string{"Review live-dispatch artifact " + artifact, "Run learn-eval to inspect cost/token telemetry trends"}
	}
	return []string{"Review dry-run artifact " + artifact, "Attach a real executor runtime when available"}
}
