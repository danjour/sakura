package gemini

import (
	"context"
	"testing"

	"sakura/internal/sakuraruntime"
)

func TestEmitDoneMarksStateDoneThroughPointer(t *testing.T) {
	t.Parallel()
	events := make(chan sakuraruntime.StreamEvent, 4)
	state := &streamState{}
	Stream{}.emitDone(context.Background(), state, events)
	close(events)

	if !state.done {
		t.Fatal("emitDone did not mark state.done = true through the pointer")
	}
	var sawDone bool
	for event := range events {
		if event.Type == sakuraruntime.StreamEventDone {
			sawDone = true
		}
	}
	if !sawDone {
		t.Fatal("emitDone did not emit a done event")
	}
}
