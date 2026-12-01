package process

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if Worker() {
		return
	}
	if len(os.Args) >= 3 && os.Args[1] == "--process-fixture" {
		switch os.Args[2] {
		case "inspect":
			input, err := io.ReadAll(os.Stdin)
			if err != nil {
				os.Exit(3)
			}
			cwd, _ := os.Getwd()
			_ = json.NewEncoder(os.Stdout).Encode(observation{
				Args: os.Args[3:], Cwd: cwd, Env: os.Getenv("AIOS_PROCESS_VALUE"),
				Inherited: os.Getenv("AIOS_PROCESS_INHERITED"),
				Length:    len(input), Digest: fmt.Sprintf("%x", sha256.Sum256(input)),
			})
		case "tree":
			child := exec.Command(os.Args[0], "--process-fixture", "pulse", os.Args[3])
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			if child.Start() != nil {
				os.Exit(4)
			}
			_ = child.Wait()
		case "pulse":
			for i := 0; ; i++ {
				_ = os.WriteFile(os.Args[3], []byte(strconv.Itoa(i)), 0600)
				time.Sleep(10 * time.Millisecond)
			}
		case "wait":
			time.Sleep(time.Minute)
		case "exit":
			fmt.Fprint(os.Stderr, "fixture stderr")
			os.Exit(23)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type observation struct {
	Args      []string
	Cwd       string
	Env       string
	Inherited string
	Length    int
	Digest    string
}

func fixtureSpec(args ...string) Spec {
	return Spec{Path: os.Args[0], Args: append([]string{"--process-fixture"}, args...)}
}
