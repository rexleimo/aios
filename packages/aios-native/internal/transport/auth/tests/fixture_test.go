package auth_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/credentials"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/mcp"
)

// All fixture entrypoints exist only in a compiled Go test executable. They are
// never installed in a production command, flag, environment or platform factory.
func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	if len(os.Args) < 3 || os.Args[1] != "--auth-fixture" {
		os.Exit(m.Run())
	}
	mode, args := os.Args[2], os.Args[3:]
	switch mode {
	case "security":
		os.Exit(security(args))
	case "server":
		serveFixture()
	case "service", "cli", "platform-service", "platform-cli":
		config := auth.DefaultConfig()
		if !strings.HasPrefix(mode, "platform-") {
			if len(args) < 2 {
				os.Exit(3)
			}
			config.Credentials = fixtureStore(args[0])
			config.CDP = cdp.Config{URL: args[1], HTTPClient: &http.Client{Transport: &http.Transport{Proxy: nil}}}
			args = args[2:]
		}
		if strings.HasSuffix(mode, "service") {
			service, err := auth.NewService(config)
			if err != nil {
				os.Exit(3)
			}
			if mcp.ServeService(context.Background(), os.Stdin, os.Stdout, service) != nil {
				os.Exit(1)
			}
			os.Exit(0)
		}
		err := auth.RunCLI(context.Background(), args, config, os.Stdout, os.Stderr)
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	default:
		os.Exit(3)
	}
	os.Exit(0)
}

type fixtureData struct {
	Entries map[string]string `json:"entries"`
	Fail    string            `json:"fail"`
}

func entry(site, account, kind string) string { return site + "\x00" + account + "\x00" + kind }

func fixtureStore(file string) credentials.Store {
	exe, _ := os.Executable()
	return credentials.NewKeychain(credentials.CommandRunner{Executable: exe, Prefix: []string{"--auth-fixture", "security", file}})
}

func security(args []string) int {
	if len(args) < 2 {
		return 2
	}
	file, verb := args[0], args[1]
	data, err := os.ReadFile(file)
	var state fixtureData
	if err != nil || json.Unmarshal(data, &state) != nil {
		return 2
	}
	flags := map[string]string{}
	for i := 2; i < len(args); i++ {
		if args[i] == "-w" && i == len(args)-1 {
			flags["read"] = "yes"
			continue
		}
		if i+1 < len(args) {
			flags[args[i]] = args[i+1]
			i++
		}
	}
	if state.Fail == "failed-add" && verb == "add-"+"generic-password" {
		fmt.Fprint(os.Stderr, "fixture-private-payload")
		return 2
	}
	if state.Fail == "timeout" {
		time.Sleep(time.Hour)
	}
	if state.Fail == "denied" || state.Fail == verb || state.Fail == "jimeng" && strings.Contains(flags["-s"], "jimeng") {
		// Deliberately hostile stderr; callers must never persist this payload.
		fmt.Fprint(os.Stderr, "access denied fixture-private-payload")
		return 1
	}
	parts := strings.Split(flags["-s"], "/")
	if len(parts) < 2 {
		return 2
	}
	kind := credentials.Password
	if len(parts) > 2 {
		kind = credentials.Username
	}
	key := entry(parts[1], flags["-a"], kind)
	value, exists := state.Entries[key]
	switch verb {
	case "find-generic-password":
		if !exists {
			fmt.Fprint(os.Stderr, "The specified item could not be found")
			return 44
		}
		if flags["read"] == "yes" {
			if state.Fail == "invalid" {
				_, _ = os.Stdout.Write([]byte{0xff})
				return 0
			}
			fmt.Fprintln(os.Stdout, value)
		}
		return 0
	case "delete-generic-password":
		if !exists {
			return 44
		}
		delete(state.Entries, key)
	case "add-generic-password":
		state.Entries[key] = flags["-w"]
	default:
		return 2
	}
	data, _ = json.Marshal(state)
	if os.WriteFile(file, data, 0600) != nil {
		return 2
	}
	return 0
}

func writeState(t *testing.T, file string, state fixtureData) {
	t.Helper()
	data, err := json.Marshal(state)
	if err != nil || os.WriteFile(file, data, 0600) != nil {
		t.Fatal("fixture state write failed")
	}
}

func osReadState(file string) (fixtureData, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return fixtureData{}, err
	}
	var state fixtureData
	err = json.Unmarshal(data, &state)
	return state, err
}

func require(t *testing.T, ok bool, message string) {
	t.Helper()
	if !ok {
		t.Fatal(message)
	}
}

func drainClose(body io.ReadCloser) { _, _ = io.Copy(io.Discard, body); _ = body.Close() }
