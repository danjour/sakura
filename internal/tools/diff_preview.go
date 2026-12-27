package tools

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	udiff "github.com/aymanbagabas/go-udiff"
	"sakura/internal/redaction"
)

const maxToolPreviewBytes = 48 * 1024

const maxToolResultFileDiffBytes = 2 * maxToolPreviewBytes

type FileDiff struct {
	// Path is the canonical absolute path required by ACP diff content. The
	// separate ChangedFiles result remains workspace-relative for local UI use.
	Path string
	// OldExists and NewExists distinguish an empty file from a missing side of a
	// create/delete/move. Empty strings alone cannot encode that difference.
	OldExists bool
	NewExists bool
	OldText   string
	NewText   string
}

func boundedFileDiff(path, oldText, newText string, oldExists, newExists bool) (FileDiff, bool) {
	if !filepath.IsAbs(path) || (!oldExists && !newExists) ||
		(oldExists == newExists && oldText == newText) ||
		len(oldText) > maxToolPreviewBytes || len(newText) > maxToolPreviewBytes ||
		!utf8.ValidString(oldText) || !utf8.ValidString(newText) ||
		unsafeDiffText(oldText) || unsafeDiffText(newText) {
		return FileDiff{}, false
	}
	return FileDiff{Path: path, OldExists: oldExists, NewExists: newExists, OldText: oldText, NewText: newText}, true
}

func unsafeDiffText(text string) bool {
	if !utf8.ValidString(text) {
		return true
	}
	hasCanonicalizableSeparator := false
	for _, r := range text {
		switch r {
		case '\n', '\r', '\t', ' ':
			continue
		}
		if unicode.IsControl(r) {
			return true
		}
		if isDiffCredentialIgnorable(r) {
			hasCanonicalizableSeparator = true
		}
	}
	if !hasCanonicalizableSeparator {
		return false
	}
	return diffTextRevealsObfuscatedSecret(text)
}

func diffTextRevealsObfuscatedSecret(text string) bool {
	// Fast path: plain ASCII without vertical tab / form feed (the only
	// ASCII runes isDiffCredentialIgnorable removes besides the kept
	// \n, \r, \t and space) has no ignorable rune, so the canonical form
	// equals the text and nothing can be revealed. This avoids a
	// per-rune unicode-table scan of whole file contents on every
	// edit/write diff preview.
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf || text[i] == '\v' || text[i] == '\f' {
			ascii = false
			break
		}
	}
	if ascii {
		return false
	}
	if !utf8.ValidString(text) {
		return false
	}
	canonical := strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\t', ' ':
			return r
		}
		if isDiffCredentialIgnorable(r) {
			return -1
		}
		return r
	}, text)
	return canonical != text && redaction.RedactString(canonical, redaction.Options{}) != canonical
}

func isDiffCredentialIgnorable(r rune) bool {
	return unicode.Is(unicode.Cf, r) ||
		unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r) ||
		unicode.Is(unicode.Variation_Selector, r) ||
		unicode.IsSpace(r)
}

func boundedUnifiedDiff(path, oldContent, newContent string) string {
	if oldContent == newContent {
		return ""
	}
	// Diffing a large file end to end allocates several times the file
	// size inside udiff even when the change is a single line, and the
	// preview only ever shows a few hunks. For large inputs first try
	// diffing just the changed window(s); anything the windowed path
	// cannot prove equivalent falls back to the full diff below, and a
	// windowed result that the size/secret checks would reject also
	// falls back so rejection semantics stay exactly as before.
	if max(len(oldContent), len(newContent)) > diffWindowMinBytes {
		if diff, ok := windowedUnifiedDiff(path, oldContent, newContent); ok &&
			len(diff) <= maxToolPreviewBytes && utf8.ValidString(diff) && !unsafeDiffText(diff) {
			return diff
		}
	}
	diff := udiff.Unified(path, path, oldContent, newContent)
	if diff == "" || len(diff) > maxToolPreviewBytes || !utf8.ValidString(diff) || unsafeDiffText(diff) {
		return ""
	}
	return diff
}

const (
	// diffWindowMinBytes is the input size above which the windowed
	// diff is attempted; below it a full udiff is already cheap.
	diffWindowMinBytes = 64 * 1024
	// diffWindowLeafBytes bounds the changed core handed to udiff in
	// one piece. Larger cores are split at a common anchor block (see
	// findDiffAnchor) or fall back to the full diff.
	diffWindowLeafBytes = 64 * 1024
	// diffWindowMaxBytes bounds a leaf window including context, so a
	// window around very long lines cannot allocate like a full diff.
	diffWindowMaxBytes = 512 * 1024
	// diffWindowContextLines is the unchanged context kept around a
	// changed core before diffing. udiff shows 3 context lines; the
	// extra lines absorb alignment sliding over repeated lines, and a
	// hunk that still reaches the window edge falls back (see
	// appendDiffLeaf).
	diffWindowContextLines = 16
	diffWindowMaxLeaves    = 128
	diffWindowMaxDepth     = 32
)

// diffSegment is a changed region between old and new content, trimmed
// to line boundaries, plus the unchanged context immediately around it.
// prefixTail/suffixHead hold at most diffWindowContextLines lines of
// that context (identical text on both sides); the AtFileStart/End
// flags record whether that context reaches the file boundary, i.e.
// whether more context exists beyond the window.
type diffSegment struct {
	oldCore, newCore  string
	oldLine, newLine  int // 0-based line number of the core start
	prefixTail        string
	suffixHead        string
	prefixAtFileStart bool
	suffixAtFileEnd   bool
	contextOverflow   bool
}

// windowedUnifiedDiff renders the same unified diff as
// udiff.Unified(path, path, oldContent, newContent) while only running
// udiff over the changed region(s) plus bounded context. It reports
// false when it cannot establish that equivalence, in which case the
// caller must use the full diff.
//
// The changed region is derived from the contents themselves (common
// line prefix/suffix), not from caller-supplied edit spans: spans are
// known in edit_file but are invalidated when format-on-write rewrites
// the result, and write_file/structured patches have no spans at all.
// Deriving the region covers every caller uniformly.
func windowedUnifiedDiff(path, oldContent, newContent string) (string, bool) {
	seg := diffSegment{
		oldCore:           oldContent,
		newCore:           newContent,
		prefixAtFileStart: true,
		suffixAtFileEnd:   true,
	}
	var hunks strings.Builder
	leaves := 0
	if !appendDiffSegment(&hunks, seg, 0, &leaves) || hunks.Len() == 0 {
		return "", false
	}
	return "--- " + path + "\n+++ " + path + "\n" + hunks.String(), true
}

func appendDiffSegment(out *strings.Builder, seg diffSegment, depth int, leaves *int) bool {
	if seg.oldCore == seg.newCore {
		return true
	}
	seg = trimDiffSegment(seg)
	if seg.oldCore == seg.newCore {
		return true
	}
	if len(seg.oldCore)+len(seg.newCore) <= diffWindowLeafBytes {
		return appendDiffLeaf(out, seg, leaves)
	}
	if depth >= diffWindowMaxDepth {
		return false
	}
	oldStart, newStart, anchorLen, ok := findDiffAnchor(seg.oldCore, seg.newCore)
	if !ok {
		return false
	}
	anchor := seg.newCore[newStart : newStart+anchorLen]
	left := diffSegment{
		oldCore:           seg.oldCore[:oldStart],
		newCore:           seg.newCore[:newStart],
		oldLine:           seg.oldLine,
		newLine:           seg.newLine,
		prefixTail:        seg.prefixTail,
		suffixHead:        firstLines(anchor, diffWindowContextLines),
		prefixAtFileStart: seg.prefixAtFileStart,
		contextOverflow:   seg.contextOverflow,
	}
	right := diffSegment{
		oldCore:         seg.oldCore[oldStart+anchorLen:],
		newCore:         seg.newCore[newStart+anchorLen:],
		oldLine:         seg.oldLine + strings.Count(seg.oldCore[:oldStart+anchorLen], "\n"),
		newLine:         seg.newLine + strings.Count(seg.newCore[:newStart+anchorLen], "\n"),
		prefixTail:      lastLines(anchor, diffWindowContextLines),
		suffixHead:      seg.suffixHead,
		suffixAtFileEnd: seg.suffixAtFileEnd,
		contextOverflow: seg.contextOverflow,
	}
	return appendDiffSegment(out, left, depth+1, leaves) &&
		appendDiffSegment(out, right, depth+1, leaves)
}

// trimDiffSegment strips the common line prefix/suffix of the cores
// into the surrounding context.
func trimDiffSegment(seg diffSegment) diffSegment {
	prefix := diffCommonLinePrefix(seg.oldCore, seg.newCore)
	if prefix > 0 {
		common := seg.oldCore[:prefix]
		commonLines := strings.Count(common, "\n")
		seg.oldLine += commonLines
		seg.newLine += commonLines
		seg.prefixTail, seg.prefixAtFileStart, seg.contextOverflow = extendPrefixTail(
			seg.prefixTail, seg.prefixAtFileStart, seg.contextOverflow, common, commonLines)
		seg.oldCore = seg.oldCore[prefix:]
		seg.newCore = seg.newCore[prefix:]
	}
	suffix := diffCommonLineSuffix(seg.oldCore, seg.newCore)
	if suffix > 0 {
		common := seg.oldCore[len(seg.oldCore)-suffix:]
		seg.suffixHead, seg.suffixAtFileEnd, seg.contextOverflow = extendSuffixHead(
			seg.suffixHead, seg.suffixAtFileEnd, seg.contextOverflow, common)
		seg.oldCore = seg.oldCore[:len(seg.oldCore)-suffix]
		seg.newCore = seg.newCore[:len(seg.newCore)-suffix]
	}
	return seg
}

// extendPrefixTail returns the last context lines of tail+common,
// tracking whether they still reach the file start. Concatenation is
// only needed when both parts are short on lines; if the combined
// context is huge (very long lines) it flags overflow instead of
// copying, and the leaf then falls back to the full diff.
func extendPrefixTail(tail string, atFileStart, overflow bool, common string, commonLines int) (string, bool, bool) {
	if commonLines >= diffWindowContextLines {
		trimmed := lastLines(common, diffWindowContextLines)
		return trimmed, atFileStart && len(tail) == 0 && len(trimmed) == len(common), overflow
	}
	if len(tail)+len(common) > diffWindowMaxBytes {
		return tail, false, true
	}
	combined := tail + common
	trimmed := lastLines(combined, diffWindowContextLines)
	return trimmed, atFileStart && len(trimmed) == len(combined), overflow
}

func extendSuffixHead(head string, atFileEnd, overflow bool, common string) (string, bool, bool) {
	if hasAtLeastLines(common, diffWindowContextLines) {
		trimmed := firstLines(common, diffWindowContextLines)
		return trimmed, atFileEnd && len(head) == 0 && len(trimmed) == len(common), overflow
	}
	if len(common)+len(head) > diffWindowMaxBytes {
		return head, false, true
	}
	combined := common + head
	trimmed := firstLines(combined, diffWindowContextLines)
	return trimmed, atFileEnd && len(trimmed) == len(combined), overflow
}

// hasAtLeastLines reports whether s contains at least n newlines,
// without scanning past the nth one.
func hasAtLeastLines(s string, n int) bool {
	for range n {
		idx := strings.IndexByte(s, '\n')
		if idx < 0 {
			return false
		}
		s = s[idx+1:]
	}
	return true
}

// appendDiffLeaf diffs one changed core with its bounded context and
// appends the hunks with line numbers adjusted to file coordinates.
func appendDiffLeaf(out *strings.Builder, seg diffSegment, leaves *int) bool {
	if seg.contextOverflow {
		return false
	}
	*leaves++
	if *leaves > diffWindowMaxLeaves {
		return false
	}
	windowOld := seg.prefixTail + seg.oldCore + seg.suffixHead
	windowNew := seg.prefixTail + seg.newCore + seg.suffixHead
	if len(windowOld)+len(windowNew) > diffWindowMaxBytes {
		return false
	}
	diff := udiff.Unified("", "", windowOld, windowNew)
	// Strip the "--- \n+++ \n" label lines; the caller emits the real
	// labels once for all leaves.
	body := diff
	for range 2 {
		nl := strings.IndexByte(body, '\n')
		if nl < 0 {
			return false
		}
		body = body[nl+1:]
	}
	if body == "" {
		return false
	}
	contextLines := strings.Count(seg.prefixTail, "\n")
	adjusted, leadingContext, trailingContext, ok := adjustHunkHeaders(
		body, seg.oldLine-contextLines, seg.newLine-contextLines)
	if !ok {
		return false
	}
	// A hunk with fewer than udiff's 3 context lines at a window edge
	// that is not the file boundary means alignment slid over repeated
	// lines to the edge of the window; the full diff might slide
	// further and show different context. Fall back rather than guess.
	if leadingContext < udiff.DefaultContextLines && !seg.prefixAtFileStart {
		return false
	}
	if trailingContext < udiff.DefaultContextLines && !seg.suffixAtFileEnd {
		return false
	}
	out.WriteString(adjusted)
	// A preview this large is rejected by the caller anyway; bail out
	// to the full path so rejection semantics stay identical.
	return out.Len() <= maxToolPreviewBytes
}

// adjustHunkHeaders rewrites "@@ -a,b +c,d @@" line numbers by the
// given offsets and reports the context lines before the first change
// of the first hunk and after the last change of the last hunk.
func adjustHunkHeaders(body string, oldOffset, newOffset int) (string, int, int, bool) {
	var out strings.Builder
	out.Grow(len(body) + 16)
	leading, trailing := 0, 0
	seenChange := false
	for len(body) > 0 {
		line := body
		if nl := strings.IndexByte(body, '\n'); nl >= 0 {
			line, body = body[:nl+1], body[nl+1:]
		} else {
			body = ""
		}
		switch {
		case strings.HasPrefix(line, "@@ -"):
			adjusted, ok := adjustHunkHeader(line, oldOffset, newOffset)
			if !ok {
				return "", 0, 0, false
			}
			out.WriteString(adjusted)
			trailing = 0
		case strings.HasPrefix(line, " "):
			if !seenChange {
				leading++
			}
			trailing++
			out.WriteString(line)
		case strings.HasPrefix(line, "+"), strings.HasPrefix(line, "-"):
			seenChange = true
			trailing = 0
			out.WriteString(line)
		default: // "\ No newline at end of file"
			out.WriteString(line)
		}
	}
	if !seenChange {
		return "", 0, 0, false
	}
	return out.String(), leading, trailing, true
}

func adjustHunkHeader(line string, oldOffset, newOffset int) (string, bool) {
	// "@@ -A[,B] +C[,D] @@\n"; a zero start (empty side, printed as
	// -0,0 / +0,0) stays zero.
	rest := strings.TrimSuffix(line, "\n")
	rest = strings.TrimSuffix(rest, " @@")
	fields := strings.Split(rest, " ")
	if len(fields) != 3 || fields[0] != "@@" {
		return "", false
	}
	oldPart, ok := adjustHunkRange(fields[1], '-', oldOffset)
	if !ok {
		return "", false
	}
	newPart, ok := adjustHunkRange(fields[2], '+', newOffset)
	if !ok {
		return "", false
	}
	return "@@ " + oldPart + " " + newPart + " @@\n", true
}

func adjustHunkRange(part string, sign byte, offset int) (string, bool) {
	if len(part) < 2 || part[0] != sign {
		return "", false
	}
	startText, countText, hasCount := strings.Cut(part[1:], ",")
	start, err := strconv.Atoi(startText)
	if err != nil || start < 0 {
		return "", false
	}
	if start > 0 {
		start += offset
	}
	if !hasCount {
		return string(sign) + strconv.Itoa(start), true
	}
	if _, err := strconv.Atoi(countText); err != nil {
		return "", false
	}
	return string(sign) + strconv.Itoa(start) + "," + countText, true
}

// findDiffAnchor finds a block of unchanged lines inside a large
// changed core at which the core can be split into independent left
// and right segments. The block must occur exactly once in both cores
// (so both sides agree on where it aligns) and span at least 8 lines,
// more than the 6 unchanged lines udiff needs to keep hunks separate,
// so hunks from the two sides can never merge in the full diff.
func findDiffAnchor(oldCore, newCore string) (oldStart, newStart, length int, ok bool) {
	var tried [5]int
	triedCount := 0
	for _, frac := range [][2]int{{1, 2}, {1, 3}, {2, 3}, {1, 4}, {3, 4}} {
		start := len(newCore) * frac[0] / frac[1]
		nl := strings.IndexByte(newCore[start:], '\n')
		if nl < 0 {
			continue
		}
		start += nl + 1
		if start == 0 || start >= len(newCore) {
			continue
		}
		duplicate := false
		for _, seen := range tried[:triedCount] {
			if seen == start {
				duplicate = true
			}
		}
		if duplicate {
			continue
		}
		tried[triedCount] = start
		triedCount++
		end, lines := start, 0
		for end < len(newCore) && lines < 64 && end-start < 8192 {
			nl := strings.IndexByte(newCore[end:], '\n')
			if nl < 0 {
				end = len(newCore)
				break
			}
			end += nl + 1
			lines++
			if lines >= 8 && end-start >= 128 {
				break
			}
		}
		if lines < 8 || end >= len(newCore) || end-start > 8192 || newCore[end-1] != '\n' {
			continue
		}
		anchor := newCore[start:end]
		if idx, count := anchorOccurrences(newCore, anchor); count != 1 || idx != start {
			continue
		}
		oldIdx, count := anchorOccurrences(oldCore, anchor)
		if count != 1 {
			continue
		}
		if oldIdx > 0 && oldCore[oldIdx-1] != '\n' {
			continue
		}
		return oldIdx, start, end - start, true
	}
	return 0, 0, 0, false
}

// anchorOccurrences returns the first index and count (capped at 2)
// of line-aligned occurrences of anchor in haystack. Only line-aligned
// occurrences can participate in a line-based diff, so scanning line
// starts with IndexByte is both sufficient and far cheaper than
// strings.Index/LastIndex with a long needle, which use Rabin-Karp
// and scan at a fraction of memequal speed.
func anchorOccurrences(haystack, anchor string) (int, int) {
	probe := anchor[:min(15, len(anchor))]
	first, count := -1, 0
	for pos := 0; pos < len(haystack); {
		if strings.HasPrefix(haystack[pos:], probe) && strings.HasPrefix(haystack[pos:], anchor) {
			if first < 0 {
				first = pos
			}
			count++
			if count > 1 {
				return first, count
			}
		}
		nl := strings.IndexByte(haystack[pos:], '\n')
		if nl < 0 {
			break
		}
		pos += nl + 1
	}
	return first, count
}

// diffCommonLinePrefix returns the length of the longest common prefix of
// a and b that ends at a line boundary.
func diffCommonLinePrefix(a, b string) int {
	i := commonPrefixBytes(a, b)
	if i == 0 {
		return 0
	}
	return strings.LastIndexByte(a[:i], '\n') + 1
}

// diffCommonLineSuffix returns the length of the longest common suffix of
// a and b that starts at a line boundary in both.
func diffCommonLineSuffix(a, b string) int {
	l := commonSuffixBytes(a, b)
	if l == 0 {
		return 0
	}
	aStart, bStart := len(a)-l, len(b)-l
	if (aStart == 0 || a[aStart-1] == '\n') && (bStart == 0 || b[bStart-1] == '\n') {
		return l
	}
	nl := strings.IndexByte(a[aStart:], '\n')
	if nl < 0 {
		return 0
	}
	return l - nl - 1
}

// commonPrefixBytes/commonSuffixBytes compare in chunks so the scan
// uses memequal instead of a byte loop; they allocate nothing.
func commonPrefixBytes(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i < n {
		chunk := min(32*1024, n-i)
		if a[i:i+chunk] == b[i:i+chunk] {
			i += chunk
			continue
		}
		for i < n && a[i] == b[i] {
			i++
		}
		break
	}
	return i
}

func commonSuffixBytes(a, b string) int {
	n := min(len(a), len(b))
	i := 0
	for i < n {
		chunk := min(32*1024, n-i)
		if a[len(a)-i-chunk:len(a)-i] == b[len(b)-i-chunk:len(b)-i] {
			i += chunk
			continue
		}
		for i < n && a[len(a)-1-i] == b[len(b)-1-i] {
			i++
		}
		break
	}
	return i
}

// lastLines returns the last n lines of s (s itself if it has fewer).
func lastLines(s string, n int) string {
	end := len(s)
	if end > 0 && s[end-1] == '\n' {
		end--
	}
	start := 0
	for range n {
		idx := strings.LastIndexByte(s[:end], '\n')
		if idx < 0 {
			return s
		}
		start = idx + 1
		end = idx
	}
	return s[start:]
}

// firstLines returns the first n lines of s (s itself if it has fewer).
func firstLines(s string, n int) string {
	pos := 0
	for range n {
		idx := strings.IndexByte(s[pos:], '\n')
		if idx < 0 {
			return s
		}
		pos += idx + 1
	}
	return s[:pos]
}
