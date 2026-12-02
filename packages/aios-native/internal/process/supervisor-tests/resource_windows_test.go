package supervisor_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"golang.org/x/sys/windows"
)

const resourceOwnerArg = "--resource-owner-fixture"

func init() {
	if len(os.Args) == 6 && os.Args[1] == resourceOwnerArg {
		count, err := strconv.Atoi(os.Args[5])
		if err != nil {
			os.Exit(30)
		}
		os.Exit(resourceOwnerFixture(os.Args[2], os.Args[3], os.Args[4], count))
	}
}

func resourceChildBytes(index int, stderr bool) []byte {
	if stderr {
		return []byte(fmt.Sprintf("child-%02d-err\xfe\x00\n", index))
	}
	return []byte(fmt.Sprintf("child-%02d-out\x00\xff\n", index))
}

func resourceOwnerFixture(mode, dir, nonce string, count int) int {
	if mode == "leaf" {
		if _, err := os.Stdout.Write(resourceChildBytes(count, false)); err != nil {
			return 31
		}
		if _, err := os.Stderr.Write(resourceChildBytes(count, true)); err != nil {
			return 32
		}
		return 0
	}
	if mode == "live" {
		if _, err := io.WriteString(os.Stdout, "live-out\x00\n"); err != nil {
			return 33
		}
		if _, err := io.WriteString(os.Stderr, "live-err\x00\n"); err != nil {
			return 34
		}
		raw, _ := json.Marshal(ready{os.Getpid(), nonce})
		if err := os.WriteFile(filepath.Join(dir, "ready.json"), raw, 0600); err != nil {
			return 35
		}
		time.Sleep(30 * time.Second)
		return 0
	}
	if _, err := io.WriteString(os.Stdout, "root-before\n"); err != nil {
		return 36
	}
	for i := 0; i < count; i++ {
		if strings.HasPrefix(mode, "debug-") {
			if err := resourceIndependentDebugger(dir, nonce, i); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 37
			}
		} else {
			cmd := exec.Command(os.Args[0], resourceOwnerArg, "leaf", dir, nonce, strconv.Itoa(i))
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return 38
			}
		}
	}
	if strings.HasSuffix(mode, "cancel") {
		cmd := exec.Command(os.Args[0], resourceOwnerArg, "live", dir, nonce, "0")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS, HideWindow: true}
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			return 39
		}
		if err := cmd.Process.Release(); err != nil {
			return 40
		}
		time.Sleep(30 * time.Second)
		return 0
	}
	if _, err := io.WriteString(os.Stdout, "root-done\n"); err != nil {
		return 41
	}
	if mode == "fast-exit23" {
		return 23
	}
	return 0
}

// Only this deliberately independently-debugged fixture uses debugger APIs.
// Production starts its root normally; original Job notifications own cleanup.
func resourceIndependentDebugger(dir, nonce string, index int) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	app, err := windows.UTF16PtrFromString(os.Args[0])
	if err != nil {
		return err
	}
	var args []string
	for _, arg := range []string{os.Args[0], resourceOwnerArg, "leaf", dir, nonce, strconv.Itoa(index)} {
		args = append(args, syscall.EscapeArg(arg))
	}
	command, err := windows.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return err
	}
	si := windows.StartupInfo{Flags: windows.STARTF_USESTDHANDLES, StdInput: windows.Handle(os.Stdin.Fd()), StdOutput: windows.Handle(os.Stdout.Fd()), StdErr: windows.Handle(os.Stderr.Fd())}
	si.Cb = uint32(unsafe.Sizeof(si))
	for _, handle := range []windows.Handle{si.StdInput, si.StdOutput, si.StdErr} {
		if err := windows.SetHandleInformation(handle, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return err
		}
	}
	var pi windows.ProcessInformation
	if err := windows.CreateProcess(app, command, nil, nil, true, windows.DEBUG_PROCESS|windows.DEBUG_ONLY_THIS_PROCESS|windows.DETACHED_PROCESS, nil, nil, &si, &pi); err != nil {
		return err
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)
	wait := windows.NewLazySystemDLL("kernel32.dll").NewProc("WaitForDebugEvent")
	continued := windows.NewLazySystemDLL("kernel32.dll").NewProc("ContinueDebugEvent")
	until := time.Now().Add(5 * time.Second)
	for time.Now().Before(until) {
		// Windows amd64 DEBUG_EVENT; fail explicitly for unsupported fixture ABI.
		event := struct {
			Code, PID, TID uint32
			Align          uint32
			Data           [160]byte
		}{}
		if unsafe.Sizeof(uintptr(0)) != 8 || unsafe.Sizeof(event) != 176 {
			return fmt.Errorf("independent-debugger fixture ABI unsupported")
		}
		ok, _, callErr := wait.Call(uintptr(unsafe.Pointer(&event)), 25)
		if ok == 0 {
			if callErr == syscall.Errno(121) {
				continue
			}
			return fmt.Errorf("fixture WaitForDebugEvent: %w", callErr)
		}
		if event.Code == 3 || event.Code == 6 {
			file := *(*windows.Handle)(unsafe.Pointer(&event.Data[0]))
			if file != 0 {
				if err := windows.CloseHandle(file); err != nil {
					return err
				}
			}
		}
		status := uint32(0x00010002)
		if event.Code == 1 {
			code := *(*uint32)(unsafe.Pointer(&event.Data[0]))
			if code != 0x80000003 && code != 0x80000004 {
				status = 0x80010001
			}
		}
		ok, _, callErr = continued.Call(uintptr(event.PID), uintptr(event.TID), uintptr(status))
		if ok == 0 {
			return fmt.Errorf("fixture ContinueDebugEvent: %w", callErr)
		}
		if event.Code == 5 {
			state, err := windows.WaitForSingleObject(pi.Process, 5000)
			if err != nil || state != windows.WAIT_OBJECT_0 {
				return fmt.Errorf("fixture debug child did not signal: %d %v", state, err)
			}
			var exit uint32
			if err := windows.GetExitCodeProcess(pi.Process, &exit); err != nil {
				return err
			}
			if exit != 0 {
				return fmt.Errorf("fixture debug child exit=%d", exit)
			}
			return nil
		}
	}
	_ = windows.TerminateProcess(pi.Process, 42)
	return fmt.Errorf("fixture debugger deadline exceeded")
}

func TestPublicJobResourceProofForFastHistoricalChildren(t *testing.T) {
	for _, mode := range []string{"fast-exit", "fast-exit23", "fast-cancel", "debug-exit", "debug-cancel"} {
		t.Run(mode, func(t *testing.T) {
			dir, foreignDir := t.TempDir(), t.TempDir()
			nonce := fmt.Sprintf("resource-public-%d-%d", os.Getpid(), time.Now().UnixNano())
			foreign := exec.Command(os.Args[0], "--join-fixture", "leaf", foreignDir, nonce+"-foreign")
			foreign.Stdout = io.Discard
			if err := foreign.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = foreign.Process.Kill(); _ = foreign.Wait() }()
			sentinel := awaitReady(t, foreignDir, nonce+"-foreign")
			sentinelHandle, err := retain(sentinel.PID)
			if err != nil {
				t.Fatal(err)
			}
			defer sentinelHandle.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			reader, writer := io.Pipe()
			defer writer.Close()
			input := &inputTracker{ReadCloser: reader}
			var out, stderr outputTracker
			run, err := process.StartOwned(ctx, process.Spec{Path: os.Args[0], Args: []string{resourceOwnerArg, mode, dir, nonce, "24"}, Cwd: dir, Env: os.Environ()}, input, &out, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			defer run.Close()
			var live *identity
			if strings.HasSuffix(mode, "cancel") {
				r := awaitReady(t, dir, nonce)
				live, err = retain(r.PID)
				if err != nil {
					t.Fatal(err)
				}
				defer live.Close()
				if ended, err := live.Ended(); err != nil || ended {
					t.Fatal("cancellation child not alive", ended, err)
				}
				cancel()
			}
			started := time.Now()
			result, waitErr := run.Wait()
			if time.Since(started) > 8*time.Second {
				t.Fatal("original public completion deadline exceeded")
			}
			p := result.JobProof
			if !result.OwnedTreeGone || !result.ReadersJoined || !result.InputJoined || result.CleanupError != nil || result.State == "unprovable" || p == nil || !p.ResourceClean || !p.JobClosed || !p.InventorySealed || !p.AccountingObserved || !p.FinalAccountingObserved || p.Authority != "original-windows-job" || !p.Frozen || !p.MembershipStable || p.TotalProcesses != p.FinalTotalProcesses || p.FinalActiveProcesses != 0 || p.TotalProcesses < 25 || p.HeldHandles != p.VerifiedHeldHandles || p.HeldHandles != p.SignaledHeldHandles {
				t.Fatalf("actual original Job/owner proof failed: result=%+v proof=%+v wait=%v stderr=%q", result, p, waitErr, stderr.String())
			}
			if p.HistoricalCoverage == "complete" && p.HeldHandles != p.TotalProcesses {
				t.Fatal("false complete historical coverage", p)
			}
			if p.HistoricalCoverage == "partial" && p.HeldHandles >= p.TotalProcesses {
				t.Fatal("false partial historical coverage", p)
			}
			if p.HistoricalCoverage != "complete" && p.HistoricalCoverage != "partial" {
				t.Fatal("successful Job coverage not reported", p)
			}
			for _, gap := range p.UnavailableHistorical {
				if gap.PID == 0 || gap.ErrorCode != uint32(windows.ERROR_INVALID_PARAMETER) {
					t.Fatal("operational error mislabeled as historical gap", gap)
				}
			}
			if mode == "fast-exit23" {
				if waitErr == nil || result.ChildExit != 23 {
					t.Fatal("exact nonzero child result lost", result, waitErr)
				}
			} else if strings.HasSuffix(mode, "cancel") {
				if waitErr == nil || result.ChildExit != 1 || result.State != "cancelled-clean" {
					t.Fatal("exact cancellation result lost", result, waitErr)
				}
				if ended, err := live.Ended(); err != nil || !ended {
					t.Fatal("live descendant did not signal", ended, err)
				}
			} else if waitErr != nil || result.ChildExit != 0 || result.State != "exited-clean" {
				t.Fatal("exact normal child result lost", result, waitErr)
			}
			var wantOut, wantErr bytes.Buffer
			wantOut.WriteString("root-before\n")
			for i := 0; i < 24; i++ {
				wantOut.Write(resourceChildBytes(i, false))
				wantErr.Write(resourceChildBytes(i, true))
			}
			if strings.HasSuffix(mode, "cancel") {
				wantOut.WriteString("live-out\x00\n")
				wantErr.WriteString("live-err\x00\n")
			} else {
				wantOut.WriteString("root-done\n")
			}
			if !bytes.Equal(out.Bytes(), wantOut.Bytes()) || !bytes.Equal(stderr.Bytes(), wantErr.Bytes()) {
				t.Fatalf("exact output changed stdout=%x stderr=%x", out.Bytes(), stderr.Bytes())
			}
			if input.active.Load() != 0 || out.active.Load() != 0 || stderr.active.Load() != 0 {
				t.Fatal("owner returned before I/O joined")
			}
			if ended, err := sentinelHandle.Ended(); err != nil || ended {
				t.Fatal("foreign sentinel changed", ended, err)
			}
			repeated, err := run.Wait()
			repeatedValue := repeated
			repeatedValue.JobProof = result.JobProof
			if repeatedValue != result || !reflect.DeepEqual(repeated.JobProof, result.JobProof) || (err == nil) != (waitErr == nil) {
				t.Fatal("repeat Wait changed actual proof")
			}
			t.Logf("mode=%s actualJobProof=%+v stdoutExact=true stderrExact=true readers/input joined sentinel=%d alive", mode, p, sentinel.PID)
		})
	}
}
