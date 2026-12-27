package tools

import (
	"fmt"
	"strings"
	"testing"

	udiff "github.com/aymanbagabas/go-udiff"
)

// Large plain-ASCII file contents are the common case for edit/write diff
// previews; the obfuscated-secret scan must not copy the whole text.
func BenchmarkDiffTextRevealsObfuscatedSecretLargeASCII(b *testing.B) {
	text := strings.Repeat("line of ordinary source code with some words 0123456789\n", 16000) // ~900KB
	b.ReportAllocs()
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if diffTextRevealsObfuscatedSecret(text) {
			b.Fatal("plain ASCII must not reveal an obfuscated secret")
		}
	}
}

func TestDiffTextRevealsObfuscatedSecretFastPath(t *testing.T) {
	secret := "sk-ant-api03-" + "abcdefghijklmnopqrstuvwxyz0123456789"
	cases := map[string]bool{
		"plain ascii text\nwith lines\tand tabs": false,
		"key = " + secret:                        false, // not obfuscated
		secret[:20] + "\v" + secret[20:]:         true,
		secret[:20] + "\f" + secret[20:]:         true,
		secret[:20] + "\u200b" + secret[20:]:     true,
		"ordinary unicode prose: coração":        false,
		"":                                       false,
	}
	for text, want := range cases {
		if got := diffTextRevealsObfuscatedSecret(text); got != want {
			t.Errorf("diffTextRevealsObfuscatedSecret(%q) = %v, want %v", text, got, want)
		}
	}
}

// largeDiffPreviewFixture builds a ~900KB file of unique lines with the
// given line indexes replaced, mirroring a small edit in a large file.
func largeDiffPreviewFixture(replaced ...int) (oldContent, newContent string) {
	const lines = 16000
	var old, updated strings.Builder
	old.Grow(lines * 56)
	updated.Grow(lines * 56)
	replace := make(map[int]bool, len(replaced))
	for _, i := range replaced {
		replace[i] = true
	}
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&old, "line %05d of ordinary source code with some words 0123456789\n", i)
		if replace[i] {
			fmt.Fprintf(&updated, "line %05d EDITED source code with different words abcdefghij\n", i)
		} else {
			fmt.Fprintf(&updated, "line %05d of ordinary source code with some words 0123456789\n", i)
		}
	}
	return old.String(), updated.String()
}

// Editing one line of a large file must not diff (and allocate for) the
// whole file just to render a small preview hunk.
func BenchmarkBoundedUnifiedDiffLargeFileSingleEdit(b *testing.B) {
	oldContent, newContent := largeDiffPreviewFixture(8000)
	b.ReportAllocs()
	b.SetBytes(int64(len(oldContent)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if boundedUnifiedDiff("large.go", oldContent, newContent) == "" {
			b.Fatal("expected a preview diff")
		}
	}
}

func BenchmarkBoundedUnifiedDiffLargeFileMultiEdit(b *testing.B) {
	oldContent, newContent := largeDiffPreviewFixture(100, 8000, 15900)
	b.ReportAllocs()
	b.SetBytes(int64(len(oldContent)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if boundedUnifiedDiff("large.go", oldContent, newContent) == "" {
			b.Fatal("expected a preview diff")
		}
	}
}

// Reference: the previous implementation, a full-file udiff, on the
// single-edit fixture above.
func BenchmarkFullUnifiedDiffLargeFileSingleEdit(b *testing.B) {
	oldContent, newContent := largeDiffPreviewFixture(8000)
	b.ReportAllocs()
	b.SetBytes(int64(len(oldContent)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if udiff.Unified("large.go", "large.go", oldContent, newContent) == "" {
			b.Fatal("expected a preview diff")
		}
	}
}
