package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	p "github.com/rexleimo/aios/packages/aios-native/internal/process"
	"io"
	"os"
	"path/filepath"
	"time"
)

type request struct {
	Path                             string
	Args, Env                        []string
	Cwd, Directory, Nonce, InputPath string
	TimeoutMS                        int
}

func digest(name string) string {
	f, e := os.Open(name)
	if e != nil {
		return e.Error()
	}
	defer f.Close()
	h := sha256.New()
	_, _ = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}
func main() {
	if p.Worker() {
		return
	}
	if len(os.Args) != 2 {
		os.Exit(2)
	}
	raw, e := os.ReadFile(os.Args[1])
	if e != nil {
		panic(e)
	}
	var q request
	if e = json.Unmarshal(raw, &q); e != nil {
		panic(e)
	}
	if q.TimeoutMS < 1 || q.TimeoutMS > 55000 || q.Nonce == "" {
		panic("invalid owned request")
	}
	if e = os.MkdirAll(q.Directory, 0700); e != nil {
		panic(e)
	}
	events, e := os.OpenFile(filepath.Join(q.Directory, "events.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		panic(e)
	}
	event := func(kind string, v any) {
		b, _ := json.Marshal(map[string]any{"kind": kind, "at": time.Now().UTC(), "nonce": q.Nonce, "value": v})
		_, _ = events.Write(append(b, 10))
		_ = events.Sync()
	}
	out, e := os.OpenFile(filepath.Join(q.Directory, "stdout"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		panic(e)
	}
	errout, e := os.OpenFile(filepath.Join(q.Directory, "stderr"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		panic(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(q.TimeoutMS)*time.Millisecond)
	defer cancel()
	event("launch-request", q)
	var input io.ReadCloser
	if q.InputPath != "" {
		f, e := os.Open(q.InputPath)
		if e != nil {
			panic(e)
		}
		input = f
	}
	run, startErr := p.StartOwned(ctx, p.Spec{Path: q.Path, Args: q.Args, Env: q.Env, Cwd: q.Cwd}, input, out, errout)
	var term p.Termination
	var waitErr, closeErr error
	if startErr == nil {
		event("original-owned-run-retained", true)
		term, waitErr = run.Wait()
		event("original-wait", map[string]any{"termination": term, "error": fmt.Sprint(waitErr)})
		closeErr = run.Close()
		event("original-close", fmt.Sprint(closeErr))
	}
	syncErr := fmt.Sprint(out.Sync(), errout.Sync())
	streamCloseErr := fmt.Sprint(out.Close(), errout.Close())
	result := map[string]any{"nonce": q.Nonce, "request": q, "startError": fmt.Sprint(startErr), "waitError": fmt.Sprint(waitErr), "closeError": fmt.Sprint(closeErr), "termination": term, "streamSync": syncErr, "streamClose": streamCloseErr, "stdoutSHA256": digest(filepath.Join(q.Directory, "stdout")), "stderrSHA256": digest(filepath.Join(q.Directory, "stderr")), "originalHandleRetained": run != nil, "joined": run != nil && term.ReadersJoined && term.InputJoined && term.OwnedTreeGone && term.CleanupError == nil}
	event("final", result)
	_ = events.Close()
	b, _ := json.MarshalIndent(result, "", "  ")
	f, e := os.OpenFile(filepath.Join(q.Directory, "result.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		panic(e)
	}
	_, _ = f.Write(b)
	_ = f.Sync()
	_ = f.Close()
	fmt.Println(string(b))
	if startErr != nil || waitErr != nil || closeErr != nil {
		os.Exit(1)
	}
}
