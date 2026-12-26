package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"sakura/internal/agent"
	"sakura/internal/config"
	"sakura/internal/sakuraruntime"
	"sakura/internal/tools"
)

func TestTurnBudgetsPinnedValues(t *testing.T) {
	if config.MaxTurnsCeiling != 500 {
		t.Fatalf("MaxTurnsCeiling = %d, want 500", config.MaxTurnsCeiling)
	}
	if agent.FallbackMaxTurns != 12 {
		t.Fatalf("FallbackMaxTurns = %d, want 12", agent.FallbackMaxTurns)
	}

	resolved, err := config.Resolve(config.ResolveOptions{Env: map[string]string{}})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved.MaxTurns != 400 || resolved.MaxTurnsSet {
		t.Fatalf("unconfigured resolve = (%d, set=%v), want (400, false)", resolved.MaxTurns, resolved.MaxTurnsSet)
	}

	file := filepath.Join(t.TempDir(), "sakura.json")
	if err := os.WriteFile(file, []byte(`{"maxTurns":40}`), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	resolved, err = config.Resolve(config.ResolveOptions{
		UserConfigPath: file,
		Env:            map[string]string{config.MaxTurnsEnv: "120"},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved.MaxTurns != 120 || !resolved.MaxTurnsSet {
		t.Fatalf("env over file = (%d, set=%v), want (120, true)", resolved.MaxTurns, resolved.MaxTurnsSet)
	}
	resolved, err = config.Resolve(config.ResolveOptions{
		UserConfigPath: file,
		Env:            map[string]string{config.MaxTurnsEnv: "999999"},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved.MaxTurns != 500 {
		t.Fatalf("over-ceiling env = %d, want clamped to 500", resolved.MaxTurns)
	}
	resolved, err = config.Resolve(config.ResolveOptions{
		UserConfigPath: file,
		Env:            map[string]string{config.MaxTurnsEnv: "not-a-number"},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved.MaxTurns != 40 {
		t.Fatalf("garbage env over file = %d, want file value 40", resolved.MaxTurns)
	}

	resolved, err = config.Resolve(config.ResolveOptions{
		UserConfigPath: file,
		Env:            map[string]string{config.MaxTurnsEnv: "120"},
		Overrides:      config.Overrides{MaxTurns: 60},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved.MaxTurns != 60 {
		t.Fatalf("override over env = %d, want 60", resolved.MaxTurns)
	}

	if got := execTurnBudget(config.ResolvedConfig{MaxTurns: 400, MaxTurnsSet: false}); got != 500 {
		t.Fatalf("execTurnBudget unset = %d, want 500", got)
	}
	if got := execTurnBudget(config.ResolvedConfig{MaxTurns: 400, MaxTurnsSet: true}); got != 400 {
		t.Fatalf("execTurnBudget set 400 = %d, want 400", got)
	}
}

type pinStubProvider struct {
	turns    [][]sakuraruntime.StreamEvent
	requests int
}

func (p *pinStubProvider) StreamCompletion(ctx context.Context, request sakuraruntime.CompletionRequest) (<-chan sakuraruntime.StreamEvent, error) {
	p.requests++
	events := []sakuraruntime.StreamEvent{{Type: sakuraruntime.StreamEventDone}}
	if p.requests <= len(p.turns) {
		events = p.turns[p.requests-1]
	}
	ch := make(chan sakuraruntime.StreamEvent, len(events))
	for _, event := range events {
		ch <- event
	}
	close(ch)
	return ch, nil
}

func pinReadTurn(t *testing.T, id string) []sakuraruntime.StreamEvent {
	t.Helper()
	return []sakuraruntime.StreamEvent{
		{Type: sakuraruntime.StreamEventToolCallStart, ToolCallID: id, ToolName: "read_file"},
		{Type: sakuraruntime.StreamEventToolCallDelta, ToolCallID: id, ArgumentsFragment: `{"path":"notes.txt"}`},
		{Type: sakuraruntime.StreamEventToolCallEnd, ToolCallID: id},
		{Type: sakuraruntime.StreamEventDone},
	}
}

func TestTurnFallbackBeatsNothing(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("write notes: %v", err)
	}
	newRegistry := func() *tools.Registry {
		registry := tools.NewRegistry()
		registry.Register(tools.NewScopedReadFileTool(root, nil))
		return registry
	}
	newProvider := func() *pinStubProvider {
		turns := make([][]sakuraruntime.StreamEvent, 12)
		for i := range turns {
			turns[i] = pinReadTurn(t, fmt.Sprintf("call-%d", i+1))
		}
		return &pinStubProvider{turns: turns}
	}

	result, err := agent.Run(context.Background(), "loop", newProvider(), agent.Options{
		Registry: newRegistry(),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Turns != 12 {
		t.Fatalf("unset MaxTurns ran %d turns, want the 12-turn fallback", result.Turns)
	}
	if result.FinalAnswer != "Agent reached maximum number of turns without a final answer." {
		t.Fatalf("unset MaxTurns answer = %q, want the max-turns answer", result.FinalAnswer)
	}

	result, err = agent.Run(context.Background(), "loop", newProvider(), agent.Options{
		Registry: newRegistry(),
		MaxTurns: 5,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Turns != 5 {
		t.Fatalf("MaxTurns 5 ran %d turns, want 5 (explicit beats fallback)", result.Turns)
	}
}
