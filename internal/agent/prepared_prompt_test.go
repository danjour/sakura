package agent

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"sakura/internal/sakuraruntime"
)

func writeGuidelines(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func preparedTestOptions(dir string) Options {
	options := Options{
		Cwd:                dir,
		Model:              "gpt-5",
		ProviderName:       "openai",
		ContextWindow:      100_000,
		AppendSystemPrompt: "extra instruction",
		Skills:             []SkillInfo{{Name: "release", Description: "Cut a release."}},
	}
	frozen := buildSystemPromptParts(options).prompt
	options.Continuation = continuationHistory(frozen)
	return options
}

func TestCheckContinuationFitsContextPreparesIdenticalPrompt(t *testing.T) {
	dir := t.TempDir()
	writeGuidelines(t, dir, "guideline v1")
	options := preparedTestOptions(dir)

	prepared, fits := CheckContinuationFitsContext("next", options)
	if !fits {
		t.Fatal("small continuation must fit")
	}
	if fits != ContinuationFitsContext("next", options) {
		t.Fatal("prepared check decision differs from ContinuationFitsContext")
	}

	got := prepared.resolveSystemPromptParts()
	want := buildSystemPromptParts(options)
	if got.prompt != want.prompt || !reflect.DeepEqual(got.sections, want.sections) {
		t.Fatal("prepared prompt differs from a fresh build")
	}
	if !strings.Contains(got.prompt, "guideline v1") {
		t.Fatal("prepared prompt missing project guidelines")
	}
}

func TestCheckContinuationFitsContextPreparesPromptWhenNotFitting(t *testing.T) {
	dir := t.TempDir()
	writeGuidelines(t, dir, "guideline v1")
	options := preparedTestOptions(dir)
	options.AutoCompactLimit = 10 // far below the seeded size: cannot fit

	prepared, fits := CheckContinuationFitsContext("next", options)
	if fits {
		t.Fatal("continuation must not fit a 10-token budget")
	}
	// The caller drops the continuation but keeps the prepared prompt.
	prepared.Continuation = nil
	if got, want := prepared.resolveSystemPromptParts().prompt, buildSystemPromptParts(options).prompt; got != want {
		t.Fatal("prepared prompt differs from a fresh build on the not-fitting path")
	}
}

func TestPreparedPromptConsumedOnce(t *testing.T) {
	dir := t.TempDir()
	writeGuidelines(t, dir, "guideline v1")
	options := preparedTestOptions(dir)

	prepared, _ := CheckContinuationFitsContext("next", options)
	writeGuidelines(t, dir, "guideline v2")

	// First resolve reuses the parts built during the check, exactly as
	// a Run starting at check time would have seen them.
	if got := prepared.resolveSystemPromptParts().prompt; !strings.Contains(got, "guideline v1") {
		t.Fatal("first resolve must reuse the prepared prompt")
	}
	// Second resolve (e.g. a retry) rebuilds and sees the new file.
	if got := prepared.resolveSystemPromptParts().prompt; !strings.Contains(got, "guideline v2") {
		t.Fatal("second resolve must rebuild instead of reusing stale parts")
	}
}

func TestPreparedPromptDiscardedWhenOptionsChange(t *testing.T) {
	dir := t.TempDir()
	writeGuidelines(t, dir, "guideline v1")
	options := preparedTestOptions(dir)

	for name, mutate := range map[string]func(*Options){
		"model":         func(o *Options) { o.Model = "claude-sonnet" },
		"provider":      func(o *Options) { o.ProviderName = "anthropic" },
		"append":        func(o *Options) { o.AppendSystemPrompt = "different" },
		"system":        func(o *Options) { o.SystemPrompt = "custom core" },
		"cwd":           func(o *Options) { o.Cwd = t.TempDir() },
		"skills":        func(o *Options) { o.Skills = nil },
		"responseStyle": func(o *Options) { o.ResponseStyle = "concise" },
		"permission":    func(o *Options) { o.PermissionMode = PermissionModePlan },
	} {
		t.Run(name, func(t *testing.T) {
			prepared, _ := CheckContinuationFitsContext("next", options)
			mutate(&prepared)
			got := prepared.resolveSystemPromptParts().prompt
			if want := buildSystemPromptParts(prepared).prompt; got != want {
				t.Fatal("changed options must rebuild, not reuse prepared parts")
			}
		})
	}
}

func TestPreparedPromptConcurrentResolve(t *testing.T) {
	dir := t.TempDir()
	writeGuidelines(t, dir, "guideline v1")
	options := preparedTestOptions(dir)
	prepared, _ := CheckContinuationFitsContext("next", options)
	want := buildSystemPromptParts(options).prompt

	const workers = 8
	prompts := make([]string, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			prompts[i] = prepared.resolveSystemPromptParts().prompt
		}()
	}
	wg.Wait()
	for i, prompt := range prompts {
		if prompt != want {
			t.Fatalf("worker %d prompt differs from a fresh build", i)
		}
	}
}

func TestRunWithPreparedPromptMatchesPlainRun(t *testing.T) {
	dir := t.TempDir()
	writeGuidelines(t, dir, "guideline v1")
	options := preparedTestOptions(dir)

	plainProvider := textAnswerProvider("ok")
	if _, err := Run(context.Background(), "next", plainProvider, options); err != nil {
		t.Fatal(err)
	}

	prepared, fits := CheckContinuationFitsContext("next", options)
	if !fits {
		t.Fatal("small continuation must fit")
	}
	preparedProvider := textAnswerProvider("ok")
	result, err := Run(context.Background(), "next", preparedProvider, prepared)
	if err != nil {
		t.Fatal(err)
	}

	if len(plainProvider.requests) != 1 || len(preparedProvider.requests) != 1 {
		t.Fatalf("requests = %d plain, %d prepared; want 1 each",
			len(plainProvider.requests), len(preparedProvider.requests))
	}
	plain := plainProvider.requests[0].Messages
	got := preparedProvider.requests[0].Messages
	if len(got) != len(plain) {
		t.Fatalf("request messages = %d, want %d", len(got), len(plain))
	}
	for i := range plain {
		if got[i].Role != plain[i].Role || got[i].Content != plain[i].Content {
			t.Fatalf("message %d differs between prepared and plain run", i)
		}
	}
	if len(result.Messages) == 0 || result.Messages[0].Role != sakuraruntime.MessageRoleSystem {
		t.Fatal("result must start with the system message")
	}
}
