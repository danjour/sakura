package lexers

import (
	"testing"

	upstream "github.com/alecthomas/chroma/v2/lexers"
)

// The lazy registry must resolve exactly what chroma's own registry does.
func TestRegistryMatchesUpstream(t *testing.T) {
	names := upstream.Names(true)
	if got := Registry().Names(true); len(got) != len(names) {
		t.Fatalf("names = %d, want %d", len(got), len(names))
	}
	for _, name := range names {
		if got, want := Get(name), upstream.Get(name); got == nil || got.Config().Name != want.Config().Name {
			t.Errorf("Get(%q) = %v, want %s", name, got, want.Config().Name)
		}
	}
	for _, file := range []string{"main.go", "a.py", "x.html", "README.md", "b.php", "c.ts", "Dockerfile", "d.yaml", "e.svelte"} {
		if got, want := Match(file), upstream.Match(file); got == nil || got.Config().Name != want.Config().Name {
			t.Errorf("Match(%q) = %v, want %s", file, got, want.Config().Name)
		}
	}
}
