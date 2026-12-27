package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// rankedFileSuggestions runs per keystroke while typing an @path; the index
// is cached, so ranking must not redo per-candidate string work.
func BenchmarkRankedFileSuggestions(b *testing.B) {
	root := b.TempDir()
	for dir := 0; dir < 40; dir++ {
		dirPath := filepath.Join(root, fmt.Sprintf("pkg%02d", dir), "internal", "components")
		if err := os.MkdirAll(dirPath, 0o755); err != nil {
			b.Fatal(err)
		}
		for file := 0; file < 100; file++ {
			name := filepath.Join(dirPath, fmt.Sprintf("component_%03d_handler.go", file))
			if err := os.WriteFile(name, []byte("package components\n"), 0o644); err != nil {
				b.Fatal(err)
			}
		}
	}
	index := buildFileSuggestionsIndex(root, maxFileWalk)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := rankedFileSuggestions(index, "comp_handler", maxFileSuggestions)
		if len(out) == 0 {
			b.Fatal("no suggestions")
		}
	}
}
