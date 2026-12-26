package openai

import "testing"

func TestPromptCacheKeyDisabledUnifiesBooleanParsing(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{"", false},
		{"1", true},
		{"0", false},
		{"false", false},
		{"yes", true},
		{"on", true},
		{"banana", true},
		{"no", false},
		{"off", false},
	}
	for _, tc := range cases {
		t.Setenv("SAKURA_DISABLE_PROMPT_CACHE_KEY", tc.value)
		if got := promptCacheKeyDisabled(); got != tc.want {
			t.Errorf("SAKURA_DISABLE_PROMPT_CACHE_KEY=%q: promptCacheKeyDisabled() = %v, want %v", tc.value, got, tc.want)
		}
	}
}
