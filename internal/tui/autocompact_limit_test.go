package tui

import (
	"strings"
	"testing"

	"sakura/internal/agent"
	"sakura/internal/config"
	"sakura/internal/sakuraruntime"
	"sakura/internal/tools"
)

func TestAutoCompactLimitReachesRunOptions(t *testing.T) {
	for _, tc := range []struct {
		name      string
		window    int
		limit     int
		wantCalls int
	}{
		{"limit below the window compacts", 10_000_000, config.MinAutoCompactLimit, 1},
		{"automatic leaves the same conversation alone", 10_000_000, 0, 0},
		{"off leaves a small-window conversation alone", 24_000, config.AutoCompactOff, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := tools.NewRegistry()
			registry.Register(continuationEchoTool{})
			big := strings.Repeat("x", 120_000)
			first := append([]sakuraruntime.StreamEvent{{Type: sakuraruntime.StreamEventText, Content: big}},
				acceptAttrToolCall("read_it", acceptAttrUsage("", 40_000, 39_000, 100))...)
			p := &acceptRoutingProvider{
				main:    [][]sakuraruntime.StreamEvent{first, acceptAttrText("feito", acceptAttrUsage("", 9_000, 300, 20))},
				summary: acceptAttrText("RESUMO", acceptAttrUsage("", 30_000, 0, 300)),
			}
			m := acceptAttrLiveModelWithLimit(t, p, registry, tc.window, agent.Options{CompactionPreserveLast: 2}, "", tc.limit)
			_ = runTextTurn(t, m, strings.Repeat("y", 40_000))
			if p.summarizeCalls != tc.wantCalls {
				t.Fatalf("summarizeCalls = %d, want %d (window %d, limit %d)", p.summarizeCalls, tc.wantCalls, tc.window, tc.limit)
			}
		})
	}
}
