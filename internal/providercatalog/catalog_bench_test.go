package providercatalog

import "testing"

var benchDescriptorSink Descriptor

// Get is called several times per TUI frame (status bar model/effort/account
// labels), so lookup cost for late-list providers and aliases matters.
func BenchmarkGet(b *testing.B) {
	for _, id := range []string{"sakura", "devin-agent", "claude", "no-such-provider"} {
		b.Run(id, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				descriptor, _ := Get(id)
				benchDescriptorSink = descriptor
			}
		})
	}
}

func TestNormalizeIDFastPathEquivalence(t *testing.T) {
	cases := map[string]string{
		"":                "",
		"sakura":          "sakura",
		"devin-agent":     "devin-agent",
		"Devin Agent":     "devin-agent",
		"  open_router ":  "open-router",
		"--a--b--":        "a-b",
		"a":               "a",
		"-":               "",
		"GPT-4.1":         "gpt-4-1",
		"claude":          "claude",
		"google-gemini-2": "google-gemini-2",
	}
	for input, want := range cases {
		if got := NormalizeID(input); got != want {
			t.Errorf("NormalizeID(%q) = %q, want %q", input, got, want)
		}
	}
}
