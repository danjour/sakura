package agent

import (
	"context"
	"strings"
	"testing"

	"sakura/internal/sakuraruntime"
)

func TestRunSeedsExtraUserMessagesAsSeparateConsecutiveUserMessages(t *testing.T) {
	provider := &mockProvider{turns: [][]sakuraruntime.StreamEvent{
		{
			{Type: sakuraruntime.StreamEventText, Content: "done"},
			{Type: sakuraruntime.StreamEventDone},
		},
	}}
	result, err := Run(context.Background(), "first prompt", provider, Options{
		Cwd: t.TempDir(),
		ExtraUserMessages: []sakuraruntime.Message{
			{Role: sakuraruntime.MessageRoleUser, Content: "second prompt"},
			{Role: sakuraruntime.MessageRoleUser, Content: "third prompt"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(provider.requests) == 0 {
		t.Fatal("expected a provider request")
	}
	messages := provider.requests[0].Messages
	tail := []string{}
	for _, message := range messages {
		if message.Role == sakuraruntime.MessageRoleUser {
			tail = append(tail, message.Content)
		}
	}
	want := []string{"first prompt", "second prompt", "third prompt"}
	if len(tail) != len(want) {
		t.Fatalf("user messages = %#v, want %#v", tail, want)
	}
	for i := range want {
		if tail[i] != want[i] {
			t.Fatalf("user message %d = %q, want %q (order); all user messages: %#v", i, tail[i], want[i], tail)
		}
	}
	for _, message := range result.Messages {
		if message.Role == sakuraruntime.MessageRoleUser && strings.Contains(message.Content, "second\nthird") {
			t.Fatal("extra user messages must not be merged into one text")
		}
	}
}

func TestRunSeedsExtraUserMessagesAfterContinuation(t *testing.T) {
	provider := &mockProvider{turns: [][]sakuraruntime.StreamEvent{
		{
			{Type: sakuraruntime.StreamEventText, Content: "done"},
			{Type: sakuraruntime.StreamEventDone},
		},
	}}
	continuation := []sakuraruntime.Message{
		{Role: sakuraruntime.MessageRoleSystem, Content: "frozen system"},
		{Role: sakuraruntime.MessageRoleUser, Content: "earlier question"},
		{Role: sakuraruntime.MessageRoleAssistant, Content: "earlier answer"},
	}
	_, err := Run(context.Background(), "first prompt", provider, Options{
		Cwd:          t.TempDir(),
		Continuation: continuation,
		ExtraUserMessages: []sakuraruntime.Message{
			{Role: sakuraruntime.MessageRoleUser, Content: "second prompt"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	messages := provider.requests[0].Messages
	var flat []string
	for _, message := range messages {
		flat = append(flat, string(message.Role)+":"+message.Content)
	}
	if len(messages) != 5 {
		t.Fatalf("seed has %d messages, want 5: %#v", len(messages), flat)
	}
	if messages[0].Role != sakuraruntime.MessageRoleSystem || messages[0].Content != "frozen system" {
		t.Fatalf("seed[0] = %#v, want the frozen system", messages[0])
	}
	if messages[1].Content != "earlier question" || messages[2].Content != "earlier answer" {
		t.Fatalf("replayed history = %#v / %#v, want earlier question/answer", messages[1].Content, messages[2].Content)
	}
	if messages[3].Role != sakuraruntime.MessageRoleUser || !strings.HasSuffix(messages[3].Content, "first prompt") {
		t.Fatalf("seed[3] = %#v, want the prompt-carrying user message", messages[3])
	}
	if messages[4].Role != sakuraruntime.MessageRoleUser || messages[4].Content != "second prompt" {
		t.Fatalf("seed[4] = %#v, want user:second prompt", messages[4])
	}
}

func TestRunSkipsEmptyAndNonUserExtraMessages(t *testing.T) {
	provider := &mockProvider{turns: [][]sakuraruntime.StreamEvent{
		{
			{Type: sakuraruntime.StreamEventText, Content: "done"},
			{Type: sakuraruntime.StreamEventDone},
		},
	}}
	_, err := Run(context.Background(), "first prompt", provider, Options{
		Cwd: t.TempDir(),
		ExtraUserMessages: []sakuraruntime.Message{
			{Role: sakuraruntime.MessageRoleUser, Content: "   "},
			{Role: sakuraruntime.MessageRoleAssistant, Content: "not a user message"},
			{Role: sakuraruntime.MessageRoleUser, Content: "second prompt"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	messages := provider.requests[0].Messages
	var userContents []string
	for _, message := range messages {
		if message.Role == sakuraruntime.MessageRoleUser {
			userContents = append(userContents, message.Content)
		}
	}
	if len(userContents) != 2 || userContents[0] != "first prompt" || userContents[1] != "second prompt" {
		t.Fatalf("user messages = %#v, want [first prompt second prompt]", userContents)
	}
}
