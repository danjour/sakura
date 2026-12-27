package tools

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	udiff "github.com/aymanbagabas/go-udiff"
)

func TestBoundedFileDiffRefusesPartialOrBinaryContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.txt")
	if diff, ok := boundedFileDiff(path, "old", "new", true, true); !ok || diff.Path != path || !diff.OldExists || !diff.NewExists || diff.OldText != "old" || diff.NewText != "new" {
		t.Fatalf("small text diff = %#v, %t", diff, ok)
	}
	for _, tc := range []struct {
		name string
		old  string
		new  string
	}{
		{"unchanged", "same", "same"},
		{"binary old", string([]byte{0xff}), "text"},
		{"binary new", "text", string([]byte{0xff})},
		{"nul old", "token=sk-proj-abc\x00def", "text"},
		{"escape new", "text", "token=sk-proj-abc\x1bdef"},
		{"c1 old", "token=sk-proj-abc\u0085def", "text"},
		{"sakura width space", "token=sk-proj-abc\u200bdef", "text"},
		{"sakura width joiner", "token=sk-proj-abc\u200ddef", "text"},
		{"byte order mark", "token=sk-proj-abc\ufeffdef", "text"},
		{"soft hyphen", "token=sk-proj-abc\u00addef", "text"},
		{"non breaking space", "token=sk-proj-abc\u00a0def", "text"},
		{"too large", strings.Repeat("a", maxToolPreviewBytes+1), "b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if diff, ok := boundedFileDiff(path, tc.old, tc.new, true, true); ok || diff != (FileDiff{}) {
				t.Fatalf("unexpected diff = %#v, %t", diff, ok)
			}
		})
	}
}

func TestBoundedFileDiffPreservesEmptyFileOperations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.txt")
	for _, tc := range []struct {
		name                 string
		oldExists, newExists bool
	}{
		{name: "create", newExists: true},
		{name: "delete", oldExists: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			diff, ok := boundedFileDiff(path, "", "", tc.oldExists, tc.newExists)
			if !ok || diff.OldExists != tc.oldExists || diff.NewExists != tc.newExists {
				t.Fatalf("empty %s = %#v, %t", tc.name, diff, ok)
			}
		})
	}
}

func TestBoundedUnifiedDiffRejectsUnsafeRichText(t *testing.T) {
	if got := boundedUnifiedDiff("safe.txt", "before\n", "after\n"); got == "" {
		t.Fatal("safe unified diff was unexpectedly omitted")
	}
	for _, content := range []string{
		"token=sk-proj-abc\x00def",
		"token=sk-proj-abc\x1bdef",
		"token=sk-proj-abc\u200bdef",
		string([]byte{0xff}),
	} {
		if got := boundedUnifiedDiff("secret.txt", content, "safe\n"); got != "" {
			t.Fatalf("unsafe rich diff = %q", got)
		}
	}

	old := strings.Repeat("unchanged\n", 12) + "form\ffeed\n" + strings.Repeat("unchanged\n", 12)
	updated := strings.Replace(old, "unchanged\n", "changed\n", 1)
	if got := boundedUnifiedDiff("safe-hunk.txt", old, updated); got == "" || strings.Contains(got, "\f") {
		t.Fatalf("safe hunk near unrelated unsafe text = %q", got)
	}
}

func TestStructuredPatchFileDiffsPreserveEmptyOperationsAndResultBudget(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	changes := []structuredPatchChange{
		{kind: structuredPatchAdd, to: structuredPatchTarget{absolute: filepath.Join(root, "created"), relative: "created"}},
		{kind: structuredPatchDelete, from: structuredPatchTarget{absolute: filepath.Join(root, "deleted"), relative: "deleted"}},
		{kind: structuredPatchUpdate, from: structuredPatchTarget{absolute: filepath.Join(root, "from"), relative: "from"}, to: structuredPatchTarget{absolute: filepath.Join(root, "to"), relative: "to"}},
	}
	diffs := fileDiffsFromStructuredPatch(".", changes)
	if len(diffs) != 4 {
		t.Fatalf("empty create/delete/move diffs = %#v", diffs)
	}
	for _, diff := range diffs {
		if diff.Path == "" || (!diff.OldExists && !diff.NewExists) {
			t.Fatalf("invalid diff = %#v", diff)
		}
	}

	large := strings.Repeat("x", maxToolResultFileDiffBytes/3+1)
	budgeted := fileDiffsFromStructuredPatch(".", []structuredPatchChange{
		{kind: structuredPatchAdd, to: structuredPatchTarget{absolute: filepath.Join(root, "one")}, after: large},
		{kind: structuredPatchAdd, to: structuredPatchTarget{absolute: filepath.Join(root, "two")}, after: "tiny"},
		{kind: structuredPatchAdd, to: structuredPatchTarget{absolute: filepath.Join(root, "three")}, after: large},
		{kind: structuredPatchAdd, to: structuredPatchTarget{absolute: filepath.Join(root, "four")}, after: large},
	})
	if len(budgeted) != 3 || filepath.Base(budgeted[0].Path) != "one" || filepath.Base(budgeted[1].Path) != "two" || filepath.Base(budgeted[2].Path) != "three" {
		t.Fatalf("ordered aggregate file-diff budget = %#v", budgeted)
	}
}

func TestStructuredPatchFileDiffsKeepEligibleSameBasenameSibling(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	diffs := fileDiffsFromStructuredPatch(".", []structuredPatchChange{
		{
			kind:  structuredPatchAdd,
			to:    structuredPatchTarget{absolute: filepath.Join(root, "a.go"), relative: "a.go"},
			after: strings.Repeat("x", maxToolPreviewBytes+1),
		},
		{
			kind:  structuredPatchAdd,
			to:    structuredPatchTarget{absolute: filepath.Join(root, "sub", "a.go"), relative: filepath.Join("sub", "a.go")},
			after: "package sub\n",
		},
	})
	if len(diffs) != 1 || diffs[0].Path != filepath.Join(root, "sub", "a.go") {
		t.Fatalf("same-basename rich diffs = %#v", diffs)
	}
}

func TestBoundedDiffPreservesOrdinaryUnicodeButRejectsObfuscatedSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unicode.txt")
	for name, content := range map[string]string{
		"family emoji":              "family: 👨‍👩‍👧‍👦\n",
		"emoji variation selector":  "heart: ❤️\n",
		"combining grapheme joiner": "ordinary\u034fprose\n",
		"nonbreaking space":         "ordinary\u00a0prose\n",
		"byte order mark":           "\ufeffdocument\n",
		"soft hyphen":               "co\u00adoperate\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := boundedFileDiff(path, "before\n", content, true, true); !ok {
				t.Fatalf("ordinary Unicode content was rejected: %q", content)
			}
			if preview := boundedUnifiedDiff("unicode.txt", "before\n", content); preview == "" {
				t.Fatal("ordinary Unicode preview was omitted")
			}
		})
	}

	secret := "sk-ant-api03-AAAABBBBCCCCDDDDEEEEFFFFGGGG"
	for name, separator := range map[string]string{
		"sakura width space":        "\u200b",
		"sakura width joiner":       "\u200d",
		"byte order mark":           "\ufeff",
		"soft hyphen":               "\u00ad",
		"nonbreaking space":         "\u00a0",
		"combining grapheme joiner": "\u034f",
		"variation selector":        "\ufe0f",
	} {
		t.Run("split "+name, func(t *testing.T) {
			obfuscated := secret[:20] + separator + secret[20:]
			if _, ok := boundedFileDiff(path, "before\n", obfuscated, true, true); ok {
				t.Fatalf("obfuscated credential produced a rich diff: %q", obfuscated)
			}
			if preview := boundedUnifiedDiff("secret.txt", "before\n", obfuscated); preview != "" {
				t.Fatalf("obfuscated credential produced preview: %q", preview)
			}
		})
	}
}

func TestWriteFileMarksSuppressedObfuscatedSecretAsRedacted(t *testing.T) {
	root := t.TempDir()
	secret := "sk-ant-api03-AAAABBBBCCCCDDDDEEEEFFFFGGGG"
	obfuscated := secret[:20] + "\u200b" + secret[20:]
	result := NewScopedWriteFileTool(root, nil).Run(t.Context(), map[string]any{
		"path": "secret.txt", "content": obfuscated,
	})
	if result.Status != StatusOK || len(result.ChangedFiles) != 1 || len(result.FileDiffs) != 0 || !result.Redacted {
		t.Fatalf("obfuscated-secret result = status=%s changed=%#v diffs=%#v redacted=%t", result.Status, result.ChangedFiles, result.FileDiffs, result.Redacted)
	}
}

func diffPreviewLines(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %05d of ordinary source code with some words", i)
	}
	return lines
}

func joinDiffLines(lines []string, sep string, trailing bool) string {
	joined := strings.Join(lines, sep)
	if trailing && len(lines) > 0 {
		joined += sep
	}
	return joined
}

func editedDiffLines(n int, edits map[int]string) []string {
	lines := diffPreviewLines(n)
	for i, text := range edits {
		lines[i] = text
	}
	return lines
}

// The windowed diff must be byte-identical to the full-file udiff for
// unambiguous changes in a large file.
func TestWindowedUnifiedDiffMatchesFullDiff(t *testing.T) {
	const n = 3000
	base := diffPreviewLines(n)
	inserted := append(append(append([]string{}, base[:1500]...),
		"inserted one", "inserted two", "inserted three"), base[1500:]...)
	deleted := append(append([]string{}, base[:1500]...), base[1503:]...)
	replaceAll := diffPreviewLines(n)
	for i := 0; i < n; i += 500 {
		replaceAll[i] = fmt.Sprintf("replaced occurrence at %05d", i)
	}
	longLines := make([]string, 100)
	for i := range longLines {
		longLines[i] = fmt.Sprintf("long %03d %s", i, strings.Repeat("x", 4000))
	}
	longEdited := append([]string{}, longLines...)
	longEdited[50] = "long 050 " + strings.Repeat("y", 4000)

	cases := map[string][2]string{
		"single edit":       {joinDiffLines(base, "\n", true), joinDiffLines(editedDiffLines(n, map[int]string{1500: "edited line"}), "\n", true)},
		"multi edit spread": {joinDiffLines(base, "\n", true), joinDiffLines(editedDiffLines(n, map[int]string{10: "edit a", 1500: "edit b", 2990: "edit c"}), "\n", true)},
		"replace all":       {joinDiffLines(base, "\n", true), joinDiffLines(replaceAll, "\n", true)},
		"edit first line":   {joinDiffLines(base, "\n", true), joinDiffLines(editedDiffLines(n, map[int]string{0: "edited first"}), "\n", true)},
		"edit last line":    {joinDiffLines(base, "\n", true), joinDiffLines(editedDiffLines(n, map[int]string{n - 1: "edited last"}), "\n", true)},
		"insert lines":      {joinDiffLines(base, "\n", true), joinDiffLines(inserted, "\n", true)},
		"delete lines":      {joinDiffLines(base, "\n", true), joinDiffLines(deleted, "\n", true)},
		"insert at start":   {joinDiffLines(base, "\n", true), "brand new first line\n" + joinDiffLines(base, "\n", true)},
		"append at end":     {joinDiffLines(base, "\n", true), joinDiffLines(base, "\n", true) + "brand new last line\n"},
		"no trailing nl edit": {joinDiffLines(base, "\n", false),
			joinDiffLines(editedDiffLines(n, map[int]string{1500: "edited line"}), "\n", false)},
		"no trailing nl last": {joinDiffLines(base, "\n", false),
			joinDiffLines(editedDiffLines(n, map[int]string{n - 1: "edited last"}), "\n", false)},
		"add trailing nl":    {joinDiffLines(base, "\n", false), joinDiffLines(base, "\n", true)},
		"remove trailing nl": {joinDiffLines(base, "\n", true), joinDiffLines(base, "\n", false)},
		"crlf edit": {joinDiffLines(base, "\r\n", true),
			joinDiffLines(editedDiffLines(n, map[int]string{1500: "edited line"}), "\r\n", true)},
		"crlf insert":  {joinDiffLines(base, "\r\n", true), joinDiffLines(inserted, "\r\n", true)},
		"long lines":   {joinDiffLines(longLines, "\n", true), joinDiffLines(longEdited, "\n", true)},
		"unicode edit": {joinDiffLines(base, "\n", true), joinDiffLines(editedDiffLines(n, map[int]string{1500: "coração editado ✓"}), "\n", true)},
		"append no nl": {joinDiffLines(base, "\n", false), joinDiffLines(base, "\n", false) + "\nappended without newline"},
		"delete last no nl": {joinDiffLines(base, "\n", false),
			joinDiffLines(base[:n-1], "\n", false)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, ok := windowedUnifiedDiff("file.txt", tc[0], tc[1])
			if !ok {
				t.Fatalf("windowed diff fell back for %s", name)
			}
			want := udiff.Unified("file.txt", "file.txt", tc[0], tc[1])
			if got != want {
				t.Fatalf("windowed diff differs from full diff\nwindowed:\n%s\nfull:\n%s", got, want)
			}
			if bounded := boundedUnifiedDiff("file.txt", tc[0], tc[1]); bounded != want && len(want) <= maxToolPreviewBytes {
				t.Fatalf("bounded diff differs from full diff\nbounded:\n%s\nfull:\n%s", bounded, want)
			}
		})
	}
}

// For ambiguous alignments (repeated lines, moved blocks) the preview
// may legitimately choose a different alignment than the full diff,
// but it must still be a valid diff that transforms old into new.
func TestBoundedUnifiedDiffAmbiguousAlignmentsStayValid(t *testing.T) {
	const n = 3000
	base := diffPreviewLines(n)

	repeated := diffPreviewLines(n)
	for i := 1400; i < 1450; i++ {
		repeated[i] = "repeated line"
	}
	repeatedDeleted := append(append([]string{}, repeated[:1425]...), repeated[1426:]...)

	blanky := diffPreviewLines(n)
	for i := 0; i < n; i += 5 {
		blanky[i] = ""
	}
	blankInserted := append(append(append([]string{}, blanky[:1500]...), ""), blanky[1500:]...)

	moved := append(append(append([]string{}, base[:100]...), base[110:2000]...), base[100:110]...)
	moved = append(moved, base[2000:]...)

	cases := map[string][2]string{
		"delete repeated line":   {joinDiffLines(repeated, "\n", true), joinDiffLines(repeatedDeleted, "\n", true)},
		"insert blank line":      {joinDiffLines(blanky, "\n", true), joinDiffLines(blankInserted, "\n", true)},
		"duplicate neighbor":     {joinDiffLines(base, "\n", true), joinDiffLines(editedDiffLines(n, map[int]string{1500: base[1499]}), "\n", true)},
		"moved block":            {joinDiffLines(base, "\n", true), joinDiffLines(moved, "\n", true)},
		"edit repeated run edge": {joinDiffLines(repeated, "\n", true), joinDiffLines(editedDiffLines(n, map[int]string{1400: "repeated line"}), "\n", true)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			preview := boundedUnifiedDiff("file.txt", tc[0], tc[1])
			if preview == "" {
				t.Fatal("expected a preview diff")
			}
			if got := applyUnifiedDiffForTest(t, tc[0], preview); got != tc[1] {
				t.Fatalf("preview does not transform old into new\npreview:\n%s", preview)
			}
		})
	}
}

// applyUnifiedDiffForTest reconstructs the new content from old plus a
// unified diff, verifying context and deleted lines against old.
func applyUnifiedDiffForTest(t *testing.T, old, diff string) string {
	t.Helper()
	var oldLines []string
	if old != "" {
		oldLines = strings.SplitAfter(old, "\n")
		if oldLines[len(oldLines)-1] == "" {
			oldLines = oldLines[:len(oldLines)-1]
		}
	}
	var out []string
	oldIdx := 0
	lastOp := byte(0)
	for _, line := range strings.SplitAfter(diff, "\n") {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "+++ "):
		case strings.HasPrefix(line, "@@ -"):
			fields := strings.Fields(line)
			startText, _, _ := strings.Cut(strings.TrimPrefix(fields[1], "-"), ",")
			start, err := strconv.Atoi(startText)
			if err != nil {
				t.Fatalf("bad hunk header %q", line)
			}
			if start > 0 {
				out = append(out, oldLines[oldIdx:start-1]...)
				oldIdx = start - 1
			}
			lastOp = '@'
		case strings.HasPrefix(line, "\\"):
			if lastOp == '+' || lastOp == ' ' {
				out[len(out)-1] = strings.TrimSuffix(out[len(out)-1], "\n")
			}
		case line[0] == ' ' || line[0] == '-':
			content := line[1:]
			if oldIdx >= len(oldLines) || (content != oldLines[oldIdx] && content != oldLines[oldIdx]+"\n") {
				t.Fatalf("diff line %q does not match old line %d", line, oldIdx+1)
			}
			if line[0] == ' ' {
				out = append(out, content)
			}
			oldIdx++
			lastOp = line[0]
		case line[0] == '+':
			out = append(out, line[1:])
			lastOp = '+'
		default:
			t.Fatalf("unexpected diff line %q", line)
		}
	}
	out = append(out, oldLines[oldIdx:]...)
	return strings.Join(out, "")
}

func TestBoundedUnifiedDiffLargeFileSecretScan(t *testing.T) {
	const n = 3000
	base := diffPreviewLines(n)
	secret := "sk-ant-api03-AAAABBBBCCCCDDDDEEEEFFFFGGGG"
	obfuscated := secret[:20] + "\u200b" + secret[20:]

	// An obfuscated secret in the changed line suppresses the preview,
	// exactly as the full-diff path does.
	edited := editedDiffLines(n, map[int]string{1500: "key = " + obfuscated})
	if got := boundedUnifiedDiff("file.txt", joinDiffLines(base, "\n", true), joinDiffLines(edited, "\n", true)); got != "" {
		t.Fatalf("obfuscated secret in edited line produced preview: %q", got)
	}
	// A control character in the changed line does the same.
	edited = editedDiffLines(n, map[int]string{1500: "bad\x00line"})
	if got := boundedUnifiedDiff("file.txt", joinDiffLines(base, "\n", true), joinDiffLines(edited, "\n", true)); got != "" {
		t.Fatalf("control character in edited line produced preview: %q", got)
	}
	// Unsafe text far from the edit is not in the hunk and must not
	// suppress (or leak into) the preview.
	far := editedDiffLines(n, map[int]string{10: "key = " + obfuscated, 1500: "edited line"})
	preview := boundedUnifiedDiff("file.txt", joinDiffLines(editedDiffLines(n, map[int]string{10: "key = " + obfuscated}), "\n", true),
		joinDiffLines(far, "\n", true))
	if preview == "" || strings.Contains(preview, obfuscated) || !strings.Contains(preview, "edited line") {
		t.Fatalf("preview near unrelated unsafe text = %q", preview)
	}
}

func TestWindowedUnifiedDiffFallbacks(t *testing.T) {
	const n = 3000
	base := joinDiffLines(diffPreviewLines(n), "\n", true)
	rewrittenLines := make([]string, n)
	for i := range rewrittenLines {
		rewrittenLines[i] = fmt.Sprintf("completely different content %05d", i)
	}
	rewritten := joinDiffLines(rewrittenLines, "\n", true)
	if _, ok := windowedUnifiedDiff("file.txt", base, rewritten); ok {
		t.Fatal("wholesale rewrite should fall back to the full diff")
	}
	if got := boundedUnifiedDiff("file.txt", base, rewritten); got != "" {
		t.Fatalf("wholesale rewrite preview should exceed the bound, got %d bytes", len(got))
	}

	// A changed line longer than the preview bound suppresses the
	// preview; a minified single-line file does the same.
	longOld := joinDiffLines(editedDiffLines(n, map[int]string{1500: strings.Repeat("x", 60*1024)}), "\n", true)
	longNew := joinDiffLines(editedDiffLines(n, map[int]string{1500: strings.Repeat("y", 60*1024)}), "\n", true)
	if got := boundedUnifiedDiff("file.txt", longOld, longNew); got != "" {
		t.Fatalf("oversized changed line produced %d-byte preview", len(got))
	}
	minifiedOld := strings.Repeat("a", 200*1024) + "\n"
	minifiedNew := strings.Repeat("a", 100*1024) + "b" + strings.Repeat("a", 100*1024-1) + "\n"
	if got := boundedUnifiedDiff("file.txt", minifiedOld, minifiedNew); got != "" {
		t.Fatalf("minified file produced %d-byte preview", len(got))
	}
	// Create/delete of a large file exceeds the bound as before.
	if got := boundedUnifiedDiff("file.txt", "", base); got != "" {
		t.Fatalf("large create produced %d-byte preview", len(got))
	}
	if got := boundedUnifiedDiff("file.txt", base, ""); got != "" {
		t.Fatalf("large delete produced %d-byte preview", len(got))
	}
}
