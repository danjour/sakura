package openai

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"sakura/internal/sakuraruntime"
)

func TestStreamCompletionEndsOnDoneWithoutClose(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		sendDone func(w http.ResponseWriter)
	}{
		{
			name: "with blank line",
			sendDone: func(w http.ResponseWriter) {
				writeSSE(w, `[DONE]`)
			},
		},
		{
			name: "without trailing blank line",
			sendDone: func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: [DONE]\n")
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			released := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeSSE(w, `{"choices":[{"delta":{"content":"hello "}}]}`)
				writeSSE(w, `{"choices":[{"delta":{"content":"world"}}],"usage":{"prompt_tokens":12,"completion_tokens":5}}`)
				tc.sendDone(w)
				select {
				case <-r.Context().Done():
				case <-released:
				}
			}))
			defer server.Close()
			defer close(released)

			provider, err := New(Options{BaseURL: server.URL + "/", Model: "gpt-test", StreamIdleTimeout: 30 * time.Second})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stream, err := provider.StreamCompletion(ctx, sakuraruntime.CompletionRequest{})
			if err != nil {
				t.Fatalf("StreamCompletion: %v", err)
			}
			done := make(chan []sakuraruntime.StreamEvent, 1)
			go func() { done <- readAll(stream) }()
			var events []sakuraruntime.StreamEvent
			select {
			case events = <-done:
			case <-time.After(2 * time.Second):
				cancel()
				t.Fatal("stream did not end after [DONE] without EOF")
			}

			var text string
			var usage sakuraruntime.Usage
			var sawUsage, sawDone, sawError bool
			for _, e := range events {
				switch e.Type {
				case sakuraruntime.StreamEventText:
					text += e.Content
				case sakuraruntime.StreamEventUsage:
					sawUsage = true
					usage = e.Usage
				case sakuraruntime.StreamEventDone:
					sawDone = true
				case sakuraruntime.StreamEventError:
					sawError = true
				}
			}
			if text != "hello world" {
				t.Fatalf("text = %q, want %q", text, "hello world")
			}
			if !sawUsage || usage.PromptTokens != 12 || usage.CompletionTokens != 5 {
				t.Fatalf("usage lost: saw=%v %+v", sawUsage, usage)
			}
			if !sawDone {
				t.Fatalf("no done event: %+v", events)
			}
			if sawError {
				t.Fatalf("unexpected error: %+v", events)
			}
		})
	}
}
