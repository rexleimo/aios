package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
)

func main() {
	if process.Worker() {
		return
	}
	code, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "INFRA:", err)
		code = 2
	}
	os.Exit(code)
}

type control struct {
	Binary, BinarySHA256, Workspace, ResultFile string
	Args, Env                                   []string
}
type fileState struct{ Path, SHA256 string }

func files(root string) ([]fileState, error) {
	var rows []fileState
	err := filepath.WalkDir(root, func(file string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == ".aios/context-db/governance/memory-candidates.jsonl" {
			return nil
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		rows = append(rows, fileState{filepath.ToSlash(rel), hex.EncodeToString(sum[:])})
		return nil
	})
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	return rows, err
}

func run() (int, error) {
	if len(os.Args) != 2 {
		return 2, errors.New("explicit remaining driver requires exactly one owned control-file argument")
	}
	controlRaw, err := os.ReadFile(os.Args[1])
	if err != nil {
		return 2, err
	}
	controlHash := sha256.Sum256(controlRaw)
	var c control
	if err = json.Unmarshal(controlRaw, &c); err != nil {
		return 2, err
	}
	raw, err := os.ReadFile(c.Binary)
	if err != nil {
		return 2, err
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != c.BinarySHA256 {
		return 2, errors.New("actual main hash mismatch")
	}
	before, err := files(c.Workspace)
	if err != nil {
		return 2, err
	}
	var stdout, stderr bytes.Buffer
	started := time.Now().UTC()
	owned, err := process.StartOwned(context.Background(), process.Spec{Path: c.Binary, Args: c.Args, Cwd: c.Workspace, Env: c.Env}, nil, &stdout, &stderr)
	if err != nil {
		return 2, err
	}
	// 等待原始拥有者和复制器后再 Close；此显式驱动不进入普通 Go 测试发现。
	termination, waitErr := owned.Wait()
	waited := time.Now().UTC()
	closeErr := owned.Close()
	closed := time.Now().UTC()
	proved := termination.State == "exited-clean" && termination.ReadersJoined && termination.InputJoined && termination.OwnedTreeGone && termination.CleanupError == nil
	waitText, closeText := "", ""
	if waitErr != nil {
		waitText = waitErr.Error()
	}
	if closeErr != nil {
		closeText = closeErr.Error()
	}
	proved = proved && waitText == closeText
	if waitErr != nil {
		var exit *exec.ExitError
		proved = proved && errors.As(waitErr, &exit) && exit.ExitCode() == termination.ChildExit
	}
	after, stateErr := files(c.Workspace)
	receipt, receiptErr := os.ReadFile(filepath.Join(c.Workspace, ".aios/context-db/governance/memory-candidates.jsonl"))
	failures := []string{}
	if termination.ChildExit != 1 {
		failures = append(failures, "exit1")
	}
	var body struct {
		OK      bool           `json:"ok"`
		Receipt map[string]any `json:"receipt"`
	}
	if json.Unmarshal(stdout.Bytes(), &body) != nil || body.OK || body.Receipt["decision"] != "DENY" || body.Receipt["reasonCode"] != "trusted_authority_unavailable" {
		failures = append(failures, "public JSON DENY")
	}
	var persisted map[string]any
	if receiptErr != nil || json.Unmarshal(bytes.TrimSpace(receipt), &persisted) != nil || !reflect.DeepEqual(persisted, body.Receipt) {
		failures = append(failures, "persisted matching DENY receipt")
	}
	if !reflect.DeepEqual(before, after) {
		failures = append(failures, "canonical/sidecar/unrelated state unchanged")
	}
	if stderr.String() != "candidate promote denied: trusted_authority_unavailable\n" {
		failures = append(failures, "native single domain diagnostic")
	}
	unchangedControl, readErr := os.ReadFile(os.Args[1])
	controlUnchanged := readErr == nil && bytes.Equal(controlRaw, unchangedControl)
	record := map[string]any{"scenario": "MR.C.promote-json-deny.file", "binarySHA256": c.BinarySHA256, "args": c.Args, "workspace": c.Workspace, "startedAt": started, "waitedAt": waited, "closedAt": closed, "termination": termination, "waitError": waitText, "closeError": closeText, "lifecycleProved": proved, "cancelInvoked": false, "recoveredPIDSignal": false, "stdoutHex": hex.EncodeToString(stdout.Bytes()), "stderrHex": hex.EncodeToString(stderr.Bytes()), "receiptHex": hex.EncodeToString(receipt), "before": before, "after": after, "contractFailures": failures, "controlRawHex": hex.EncodeToString(controlRaw), "controlSHA256": hex.EncodeToString(controlHash[:]), "controlUnchanged": controlUnchanged}
	raw, err = json.MarshalIndent(record, "", "  ")
	if err != nil {
		return 2, err
	}
	if err = os.WriteFile(c.ResultFile, append(raw, '\n'), 0600); err != nil {
		return 2, err
	}
	if !proved || stateErr != nil || !controlUnchanged {
		return 2, fmt.Errorf("original owner/readers/input/Wait/Close/control unproven: %+v state=%v", termination, stateErr)
	}
	for _, failure := range failures {
		fmt.Println("CONTRACT_FAILURE:", failure)
	}
	fmt.Printf("REMAINING_OBSERVATION scenario=MR.C.promote-json-deny.file lifecycle=natural-joined failures=%d\n", len(failures))
	if len(failures) > 0 {
		return 1, nil
	}
	return 0, nil
}
