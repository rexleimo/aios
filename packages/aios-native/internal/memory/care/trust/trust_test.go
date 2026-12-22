package trust

import "testing"

func TestTrustOrderChannelAndLeastTrusted(t *testing.T) {
	if !(rank(ToolResult) < rank(ModelGenerated) && rank(ModelGenerated) < rank(OperatorAuthored)) {
		t.Fatal("strict partial order violated")
	}
	if FromChannel("cli") != OperatorAuthored || FromChannel("tool_result") != ToolResult || FromChannel("mcp") != ModelGenerated || FromChannel("dream") != ModelGenerated {
		t.Fatal("channel mapping mismatch")
	}
	if got := Resolve("mcp", string(OperatorAuthored)); got != ModelGenerated {
		t.Fatalf("caller self-asserted higher class: %s", got)
	}
	if got := Resolve("cli", string(ToolResult)); got != ToolResult {
		t.Fatalf("lower requested class must clamp down: %s", got)
	}
	if got := LeastTrusted(OperatorAuthored, ToolResult, ModelGenerated); got != ToolResult {
		t.Fatalf("least trusted mismatch: %s", got)
	}
	if Normalize("weird") != ModelGenerated {
		t.Fatal("unknown must default to model_generated")
	}
}
