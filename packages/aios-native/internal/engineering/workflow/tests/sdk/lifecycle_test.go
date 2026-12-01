package workflowsdk_test

import (
	"github.com/rexleimo/aios/packages/aios-native/internal/process"
	"os"
	"testing"
)

// Real subprocess lifetime support is required when this test executable hosts SDK calls.
func TestMain(m *testing.M) {
	if process.Worker() {
		return
	}
	os.Exit(m.Run())
}
