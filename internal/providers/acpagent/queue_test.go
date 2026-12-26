package acpagent

import (
	"strings"
	"testing"

	"sakura/internal/sakuraruntime"
)

func TestDelayedConsumerPreservesConsecutiveTokensAndReasoning(t *testing.T) {
	q := newEventQueue()
	const count = 6000
	for _, part := range []sakuraruntime.StreamEvent{
		{Type: sakuraruntime.StreamEventText, Content: "a"},
		{Type: sakuraruntime.StreamEventReasoning, Content: "b"},
		{Type: sakuraruntime.StreamEventText, Content: "c"},
	} {
		for range count {
			q.push(part)
		}
	}
	q.close()
	var text strings.Builder
	q.drain(func(e sakuraruntime.StreamEvent) {
		switch e.Type {
		case sakuraruntime.StreamEventText:
			text.WriteString(e.Content)
		case sakuraruntime.StreamEventReasoning:
			if e.Content != strings.Repeat("b", count) || text.String() != strings.Repeat("a", count) {
				t.Fatal("reasoning lost or reordered")
			}
			text.WriteString("|")
		default:
			t.Fatalf("unexpected event: %+v", e)
		}
	})
	if text.String() != strings.Repeat("a", count)+"|"+strings.Repeat("c", count) {
		t.Fatal("text lost or reordered behind a slow consumer")
	}
}
