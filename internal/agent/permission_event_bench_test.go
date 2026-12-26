package agent

import (
	"testing"

	"sakura/internal/sandbox"
)

// With a sandbox decision already in hand, buildPermissionEvent must not
// re-classify the command: the decision carries the risk.
func BenchmarkBuildPermissionEventWithDecision(b *testing.B) {
	call := ToolCall{ID: "call_bench", Name: "bash", Arguments: `{}`}
	args := map[string]any{
		"command": "mkdir -p build && cd build && cmake .. -DCMAKE_BUILD_TYPE=Release && make -j4 && ./run_tests --verbose",
	}
	decision := &sandbox.Decision{Action: sandbox.ActionPrompt, Reason: "runs a shell command"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		event, ok := buildPermissionEvent(call, promptShellTool{}, args, false, PermissionModeAsk, Options{}, decision)
		if !ok || event.Action != PermissionActionPrompt {
			b.Fatalf("event=%+v ok=%v", event, ok)
		}
	}
}
