package agent

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"sakura/internal/sakuraruntime"
)

var markerPattern = regexp.MustCompile(`msg-\d+`)

type sizeLimitedSummarizer struct {
	maxMarkers int
	calls      int32
}

func (p *sizeLimitedSummarizer) StreamCompletion(_ context.Context, request sakuraruntime.CompletionRequest) (<-chan sakuraruntime.StreamEvent, error) {
	atomic.AddInt32(&p.calls, 1)
	text := request.Messages[len(request.Messages)-1].Content
	markers := markerPattern.FindAllString(text, -1)
	ch := make(chan sakuraruntime.StreamEvent, 2)
	if len(markers) > p.maxMarkers {
		ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventError, Error: "context length exceeded"}
		close(ch)
		return ch, nil
	}
	ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventText, Content: strings.Join(markers, " ")}
	ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventDone}
	close(ch)
	return ch, nil
}

type errorSummarizer struct {
	message string
	calls   int32
}

func (p *errorSummarizer) StreamCompletion(_ context.Context, _ sakuraruntime.CompletionRequest) (<-chan sakuraruntime.StreamEvent, error) {
	atomic.AddInt32(&p.calls, 1)
	ch := make(chan sakuraruntime.StreamEvent, 1)
	ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventError, Error: p.message}
	close(ch)
	return ch, nil
}

type compressingSummarizer struct {
	maxMarkers int
	calls      int32
}

func (p *compressingSummarizer) StreamCompletion(_ context.Context, request sakuraruntime.CompletionRequest) (<-chan sakuraruntime.StreamEvent, error) {
	atomic.AddInt32(&p.calls, 1)
	text := request.Messages[len(request.Messages)-1].Content
	ch := make(chan sakuraruntime.StreamEvent, 2)
	if len(markerPattern.FindAllString(text, -1)) > p.maxMarkers {
		ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventError, Error: "context length exceeded"}
		close(ch)
		return ch, nil
	}
	ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventText, Content: "S"}
	ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventDone}
	close(ch)
	return ch, nil
}

func TestSummarizeWithFallbackReSummarizesPartialsIntoOne(t *testing.T) {
	messages := make([]sakuraruntime.Message, 4)
	for i := range messages {
		messages[i] = sakuraruntime.Message{Role: sakuraruntime.MessageRoleUser, Content: fmt.Sprintf("msg-%d body", i)}
	}
	provider := &compressingSummarizer{maxMarkers: 2}

	summary, err := summarizeWithPlanner(context.Background(), provider, messages, nil, newContextPlanner(contextPlannerConfig{}), nil)
	if err != nil {
		t.Fatalf("summarizeWithPlanner failed: %v", err)
	}
	if strings.Contains(summary, "\n\n") {
		t.Fatalf("expected a single re-summarized result, got a joined blob: %q", summary)
	}
	if summary != "S" {
		t.Fatalf("summary = %q, want the reduced %q", summary, "S")
	}
}

func TestSummarizeWithFallbackChunksOnContextLimit(t *testing.T) {
	const n = 8
	messages := make([]sakuraruntime.Message, n)
	for i := range messages {
		messages[i] = sakuraruntime.Message{Role: sakuraruntime.MessageRoleUser, Content: fmt.Sprintf("msg-%d some content", i)}
	}
	provider := &sizeLimitedSummarizer{maxMarkers: 2}

	summary, err := summarizeWithPlanner(context.Background(), provider, messages, nil, newContextPlanner(contextPlannerConfig{}), nil)
	if err != nil {
		t.Fatalf("summarizeWithPlanner failed: %v", err)
	}
	for i := 0; i < n; i++ {
		if !strings.Contains(summary, fmt.Sprintf("msg-%d", i)) {
			t.Fatalf("combined summary missing msg-%d: %q", i, summary)
		}
	}
	if got := atomic.LoadInt32(&provider.calls); got < 2 {
		t.Fatalf("expected multiple calls from splitting, got %d", got)
	}
}

func TestSummarizeWithFallbackPropagatesNonContextErrors(t *testing.T) {
	provider := &errorSummarizer{message: "auth error: invalid key"}
	_, err := summarizeWithPlanner(context.Background(), provider, []sakuraruntime.Message{
		{Role: sakuraruntime.MessageRoleUser, Content: "msg-0"},
		{Role: sakuraruntime.MessageRoleUser, Content: "msg-1"},
	}, nil, newContextPlanner(contextPlannerConfig{}), nil)
	if err == nil {
		t.Fatal("expected a non-context-limit error to propagate")
	}
	if got := atomic.LoadInt32(&provider.calls); got != 1 {
		t.Fatalf("a non-context error must not trigger splitting/retry, calls=%d", got)
	}
}

func TestSummarizeWithFallbackSingleMessageContextLimitSurfaces(t *testing.T) {
	provider := &sizeLimitedSummarizer{maxMarkers: 0}
	_, err := summarizeWithPlanner(context.Background(), provider, []sakuraruntime.Message{
		{Role: sakuraruntime.MessageRoleUser, Content: "msg-0 too big"},
	}, nil, newContextPlanner(contextPlannerConfig{}), nil)
	if err == nil {
		t.Fatal("expected the context-limit error to surface for an unsplittable single message")
	}
}

type usageReportingSummarizer struct{}

func (usageReportingSummarizer) StreamCompletion(_ context.Context, _ sakuraruntime.CompletionRequest) (<-chan sakuraruntime.StreamEvent, error) {
	ch := make(chan sakuraruntime.StreamEvent, 3)
	ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventText, Content: "summary"}
	ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventUsage, Usage: sakuraruntime.Usage{PromptTokens: 100, CompletionTokens: 20}}
	ch <- sakuraruntime.StreamEvent{Type: sakuraruntime.StreamEventDone}
	return ch, nil
}

func TestSummarizeForwardsUsageButNotText(t *testing.T) {
	var got sakuraruntime.Usage
	var calls int
	summary, err := summarizeWithPlanner(context.Background(), usageReportingSummarizer{}, []sakuraruntime.Message{
		{Role: sakuraruntime.MessageRoleUser, Content: "hello"},
	}, func(u sakuraruntime.Usage) { calls++; got = u }, newContextPlanner(contextPlannerConfig{}), nil)
	if err != nil {
		t.Fatalf("summarize failed: %v", err)
	}
	if summary != "summary" {
		t.Fatalf("unexpected summary: %q", summary)
	}
	if calls != 1 {
		t.Fatalf("expected OnUsage to fire once, got %d", calls)
	}
	if got.PromptTokens != 100 || got.CompletionTokens != 20 {
		t.Fatalf("unexpected forwarded usage: %#v", got)
	}
}
