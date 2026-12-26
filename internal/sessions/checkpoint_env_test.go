package sessions

import "testing"

func TestCheckpointsEnabledUnifiesBooleanParsing(t *testing.T) {
	cases := []struct {
		value string
		want  bool
	}{
		{"", true},
		{"off", false},
		{"OFF", false},
		{" off ", false},
		{"0", false},
		{"false", false},
		{"no", false},
		{"1", true},
		{"true", true},
		{"yes", true},
		{"on", true},
		{"banana", true},
	}
	for _, tc := range cases {
		t.Setenv("SAKURA_CHECKPOINTS", tc.value)
		if got := CheckpointsEnabled(); got != tc.want {
			t.Errorf("SAKURA_CHECKPOINTS=%q: CheckpointsEnabled() = %v, want %v", tc.value, got, tc.want)
		}
	}
}
