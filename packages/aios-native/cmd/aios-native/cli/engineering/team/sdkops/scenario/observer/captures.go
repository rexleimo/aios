package observer

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-native/cli/engineering/team/sdkops/scenario"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/adapters"
	"github.com/rexleimo/aios/packages/aios-native/internal/engineering/execution/clients"
	p "github.com/rexleimo/aios/packages/aios-native/internal/engineering/workflow/plan"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

func validatePrivateClients(setup scenario.Setup, fixture scenario.PreparedCase) error {
	if fixture.PrivateClientRoot == "" || fixture.ClientBinarySHA256 == "" || len(fixture.Invocations) == 0 {
		return errors.New("explicit source-pinned finite client executables required")
	}
	rel, err := filepath.Rel(setup.Workspace, fixture.PrivateClientRoot)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return errors.New("client PATH escapes owned fixture workspace")
	}
	entries, err := os.ReadDir(fixture.PrivateClientRoot)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return errors.New("client PATH must contain only pinned executable files")
		}
		raw, err := os.ReadFile(filepath.Join(fixture.PrivateClientRoot, entry.Name()))
		if err != nil {
			return err
		}
		if scenario.Digest(raw) != fixture.ClientBinarySHA256 {
			return errors.New("client executable differs from actual compiled finite fixture")
		}
	}
	for _, input := range fixture.Invocations {
		found := false
		for _, pair := range input.Caller.Env {
			key, value, ok := strings.Cut(pair, "=")
			if ok && strings.EqualFold(key, "PATH") {
				found = true
				if !strings.EqualFold(filepath.Clean(value), filepath.Clean(fixture.PrivateClientRoot)) {
					return errors.New("invocation PATH is not exclusively the owned finite clients")
				}
			}
		}
		if !found {
			return errors.New("invocation requires explicit private PATH")
		}
	}
	return nil
}

func (h *Host) capture(request observation, fixture scenario.PreparedCase) error {
	if request.Op != "invoke-client" && request.Op != "pi-rpc" {
		return errors.New("capture readback is not bound to this operation")
	}
	executable := filepath.Join(fixture.PrivateClientRoot, request.Command)
	if filepath.Ext(executable) == "" {
		executable += ".exe"
	}
	body, err := os.ReadFile(executable)
	if err != nil {
		return err
	}
	executableSHA := scenario.Digest(body)
	if executableSHA != fixture.ClientBinarySHA256 {
		return errors.New("observed executable is not the actual pinned finite client")
	}
	if !strings.HasPrefix(filepath.Base(request.Directory), "aios-execution-capture-") {
		return errors.New("actual canonical capture directory required")
	}
	raw, err := os.ReadFile(filepath.Join(request.Directory, "capture.json"))
	if err != nil {
		return err
	}
	var capture map[string]any
	if err = json.Unmarshal(raw, &capture); err != nil {
		return err
	}
	marker, err := os.ReadFile(filepath.Join(request.Directory, "owner.json"))
	if err != nil {
		return err
	}
	var owner struct{ Nonce string }
	if err = json.Unmarshal(marker, &owner); err != nil {
		return err
	}
	duplex := request.Op == "pi-rpc" && capture["kind"] == "aios.execution-duplex-capture.v1"
	if (!duplex && (capture["kind"] != "aios.execution-capture.v1" || capture["nonce"] != request.Nonce)) || owner.Nonce != request.Nonce {
		return errors.New("actual Execution capture owner/nonce differs")
	}
	stdout, err := os.ReadFile(filepath.Join(request.Directory, "stdout"))
	if err != nil {
		return err
	}
	stderr, err := os.ReadFile(filepath.Join(request.Directory, "stderr"))
	if err != nil {
		return err
	}
	if scenario.Digest(stdout) != capture["stdoutSHA256"] || scenario.Digest(stderr) != capture["stderrSHA256"] {
		return errors.New("actual Execution stream hashes differ")
	}
	proof, ok := capture["termination"].(map[string]any)
	if duplex {
		status, valid := capture["status"].(map[string]any)
		if !valid || status["Nonce"] != request.Nonce || status["Closed"] != true || status["LocalIOJoined"] != true {
			return errors.New("canonical duplex status has incomplete IO closure")
		}
		proof, ok = status["Process"].(map[string]any)
	}
	if !ok {
		return errors.New("actual canonical termination record required")
	}
	for _, key := range []string{"ReadersJoined", "InputJoined", "OwnedTreeGone"} {
		if proof[key] != true {
			return errors.New("original canonical process join is incomplete")
		}
	}
	if proof["CleanupError"] != nil {
		return errors.New("original canonical process cleanup failed")
	}
	job, ok := proof["jobProof"].(map[string]any)
	if !ok || job["authority"] != "original-windows-job" || job["jobClosed"] != true || job["resourceClean"] != true || job["finalActiveProcesses"] != float64(0) {
		return errors.New("actual original Job resource closure required")
	}
	if err = os.MkdirAll(filepath.Join(h.Setup.Workspace, "raw"), 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Join(h.Setup.Workspace, "raw"), "canonical-capture-")
	if err != nil {
		return err
	}
	for name, body := range map[string][]byte{"capture.json": raw, "owner.json": marker, "stdout": stdout, "stderr": stderr} {
		if err = os.WriteFile(filepath.Join(dir, name), body, 0600); err != nil {
			return err
		}
	}
	readback := map[string]any{"kind": "canonical-capture", "command": request.Command, "executable": executable, "executableSHA256": executableSHA, "args": request.Args, "nonce": request.Nonce, "directory": dir, "captureSHA256": scenario.Digest(raw), "stdoutSHA256": scenario.Digest(stdout), "stderrSHA256": scenario.Digest(stderr), "termination": proof, "historicalCoverage": job["historicalCoverage"], "collection": capture["collection"], "stdoutBytes": len(stdout)}
	h.mu.Lock()
	h.effects[request.ScenarioID] = append(h.effects[request.ScenarioID], readback)
	h.mu.Unlock()
	return nil
}

func (h *Host) invocationFacts(request observation, fixture scenario.PreparedCase, raw []byte) (map[string]any, error) {
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	values, _ := value["invocations"].([]any)
	if len(values) != len(fixture.Invocations) {
		return nil, errors.New("actual invocation count differs from finite request assembly")
	}
	unsupported := true
	for _, input := range fixture.Invocations {
		if input.Profile == nil {
			var err error
			input.Profile, err = adapters.TeamProfile(context.Background(), input.Client, input.Caller.Env)
			if err != nil {
				return nil, err
			}
		}
		_, supported, err := clients.PlanInvocation(input, 2)
		if err != nil {
			return nil, err
		}
		unsupported = unsupported && !supported
	}
	h.mu.Lock()
	captures := append([]map[string]any(nil), h.effects[request.ScenarioID]...)
	h.mu.Unlock()
	commands := map[string]bool{}
	finite := 0
	for _, capture := range captures {
		commands[capture["command"].(string)] = true
		if capture["executableSHA256"] == fixture.ClientBinarySHA256 {
			finite++
		}
	}
	facts := map[string]any{"actualStrategyCount": len(commands), "absentStrategiesRemainUnsupported": unsupported && len(captures) == 0, "realClientsLaunched": len(captures) - finite, "canonicalCaptureReadbacks": captures, "historicalHandleCoverage": "partial/frozen-current"}
	if len(captures) > 0 {
		first := captures[0]
		last := captures[len(captures)-1]
		stdout, err := os.ReadFile(filepath.Join(first["directory"].(string), "stdout"))
		if err != nil {
			return nil, err
		}
		stderr, err := os.ReadFile(filepath.Join(first["directory"].(string), "stderr"))
		if err != nil {
			return nil, err
		}
		facts["stdout"] = string(stdout)
		facts["stderr"] = string(stderr)
		facts["rawStdoutPreserved"] = value["protocolOutput"] == string(stdout)
		facts["receiptFabricated"] = value["receipt"] != nil || value["evidenceReceipt"] != nil
		if fixture.CaptureProbe != nil && len(captures) == 2 {
			rows, err := clientEvents(fixture.ClientEvents)
			if err != nil {
				return nil, err
			}
			var inputs []float64
			for _, row := range rows {
				if row["type"] == "stdin" {
					n, _ := row["bytes"].(float64)
					inputs = append(inputs, n)
				}
			}
			facts["asyncAndSyncLimitsKeptDistinct"] = len(stdout) > 1024*1024 && last["stdoutBytes"] == 1024*1024 && last["collection"] == "source-buffer-overflow" && len(inputs) == 2 && inputs[0] > 8*1024*1024 && inputs[1] == inputs[0]
			facts["clientEventsPath"] = fixture.ClientEvents
		}
		facts["upstreamRetry"] = len(captures) > 1
		proof := last["termination"].(map[string]any)
		facts["cleanupBarrierRequired"] = proof["ReadersJoined"] == true && proof["InputJoined"] == true && proof["OwnedTreeGone"] == true
		if len(fixture.Invocations) == 1 {
			input := fixture.Invocations[0]
			if input.Profile == nil {
				input.Profile, err = adapters.TeamProfile(context.Background(), input.Client, input.Caller.Env)
				if err != nil {
					return nil, err
				}
			}
			input.Profile.CodexOutput = fixture.CodexOutput
			plan, supported, err := clients.PlanInvocation(input, 2)
			if err != nil {
				return nil, err
			}
			expected := append([]string{"exec"}, plan.CodexUnattendedArgs...)
			expected = append(expected, plan.CodexConfigArgs...)
			expected = append(expected, plan.RoutedExtraArgs...)
			expected = append(expected, "-")
			var actual []string
			encoded, err := p.MarshalJSONValue(value["executedArgs"])
			if err != nil {
				return nil, err
			}
			if err = json.Unmarshal(encoded, &actual); err != nil {
				return nil, err
			}
			facts["fallbackFinalArgvPreserved"] = supported && len(captures) == 3 && reflect.DeepEqual(expected, last["args"]) && reflect.DeepEqual(actual, last["args"])
		}
	}
	return facts, nil
}
