package execution_test

import (
	"encoding/json"
	"os"
	"runtime"
	"strconv"
	"testing"
)

func TestEXEC_A22_ActualRuntimeIdentity(t *testing.T) {
	if want := os.Getenv("EXECUTION_REQUIRE_GO"); want != "" && runtime.Version() != want {
		t.Fatalf("actual Go=%s required=%s", runtime.Version(), want)
	}
	if want := os.Getenv("EXECUTION_REQUIRE_UID"); want != "" && strconv.Itoa(os.Getuid()) != want {
		t.Fatalf("actual uid=%d required=%s", os.Getuid(), want)
	}
	raw, _ := json.Marshal(map[string]any{"go": runtime.Version(), "os": runtime.GOOS, "arch": runtime.GOARCH, "uid": os.Getuid()})
	t.Logf("ACTUAL_RUNTIME_IDENTITY %s", raw)
}
