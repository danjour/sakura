package tools

import (
	"strings"
	"testing"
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
