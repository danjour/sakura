package agent

import (
	"os"
	"path/filepath"
	"testing"

	"sakura/internal/sakuraruntime"
)

var (
	benchPromptSink string
	benchFitsSink   bool
)

// resumedTurnOptions builds Options for a resumed turn against this repo
// itself, so the workspace scan/guideline/repo-map work in
// buildSystemPromptParts matches a real resumed turn in a large tree.
func resumedTurnOptions(b *testing.B) Options {
	b.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		b.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err != nil {
		b.Skipf("repo root not found from package dir: %v", err)
	}
	options := Options{
		Cwd:           root,
		Model:         "gpt-5",
		ProviderName:  "openai",
		ContextWindow: 200_000,
		Skills: []SkillInfo{
			{Name: "code-review", Description: "Review a diff for bugs and regressions."},
			{Name: "release", Description: "Cut and publish a release."},
		},
	}
	frozen := buildSystemPromptParts(options).prompt
	options.Continuation = []sakuraruntime.Message{
		{Role: sakuraruntime.MessageRoleSystem, Content: frozen},
		{Role: sakuraruntime.MessageRoleUser, Content: "investigate the parser"},
		{Role: sakuraruntime.MessageRoleAssistant, Content: "done"},
	}
	return options
}

// BenchmarkResumedTurnPromptPrepared mirrors the resumed-turn path:
// CheckContinuationFitsContext builds the system prompt to size the
// continuation and Run reuses those parts (resolveSystemPromptParts)
// instead of building the prompt a second time.
func BenchmarkResumedTurnPromptPrepared(b *testing.B) {
	options := resumedTurnOptions(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		prepared, fits := CheckContinuationFitsContext("next step", options)
		benchFitsSink = fits
		benchPromptSink = prepared.resolveSystemPromptParts().prompt
	}
}

// BenchmarkContinuationFitsContext measures the check alone: one prompt
// build plus tool partitioning and token estimation.
func BenchmarkContinuationFitsContext(b *testing.B) {
	options := resumedTurnOptions(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchFitsSink = ContinuationFitsContext("next step", options)
	}
}

// BenchmarkSystemPromptFingerprint measures the guard that lets Run
// reuse prepared parts safely; it must stay far below a prompt build.
func BenchmarkSystemPromptFingerprint(b *testing.B) {
	options := resumedTurnOptions(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchPromptSink = systemPromptFingerprint(options)
	}
}

// BenchmarkBuildSystemPromptParts measures a single prompt build, the
// floor a resumed turn should approach once the duplicate build is gone.
func BenchmarkBuildSystemPromptParts(b *testing.B) {
	options := resumedTurnOptions(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchPromptSink = buildSystemPromptParts(options).prompt
	}
}
