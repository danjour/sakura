package tui

import (
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

const (
	defaultStartupWidth  = 96
	defaultStartupHeight = 30
	minStartupWidth      = 58
)

// emptyStateChromeRows is the idle footer below the empty body: the composer box.
const emptyStateChromeRows = 3

func (m model) startupNoticeRows() []transcriptRow {
	rows := make([]transcriptRow, 0, 4)
	for _, row := range m.transcript {
		if row.startupNotice {
			rows = append(rows, row)
		}
	}
	return rows
}

func (m model) startupNoticeLines(width int) []string {
	notices := m.startupNoticeRows()
	if len(notices) == 0 {
		return nil
	}
	lines := make([]string, 0, len(notices))
	for _, row := range notices {
		lines = append(lines, strings.Split(renderSystemNote(row.text, width), "\n")...)
	}
	for index := range lines {
		lines[index] = fitStyledLine(lines[index], width)
	}
	return lines
}

func (m model) emptyStateRows() int {
	height := m.height
	if height <= 0 {
		height = defaultStartupHeight
	}
	rows := height - emptyStateChromeRows
	if m.composerIdleHint() != "" {
		rows--
	}
	if m.statuslineCfg.IsCustom() {
		rows--
	}
	return rows
}

func (m model) emptyStateWithOverlay(width int, overlay string) string {
	lines := viewLines(overlay)
	for index := range lines {
		lines[index] = fitStyledLine(lines[index], width)
	}
	notices := m.startupNoticeLines(width)
	available := normalizedStartupHeight(m.height) - 5
	if m.titleBarInTranscriptBody() {
		available -= titleBarRows
	}
	gap := maxInt(0, (available-len(lines))/2)
	if body := m.overlayBodyHeight(width); 2*gap+len(lines) > body {
		gap = maxInt(0, (body-len(lines))/2)
	}
	if len(notices) == 0 {
		return strings.Repeat("\n", gap) + strings.Join(lines, "\n") + strings.Repeat("\n", gap)
	}
	body := m.overlayBodyHeight(width)
	target := body
	if m.height <= 0 {
		target = available
	}
	if gap+len(lines)+len(notices) > target {
		return strings.Repeat("\n", gap) + strings.Join(lines, "\n") + strings.Repeat("\n", gap)
	}
	middle := target - gap - len(lines) - len(notices)
	out := make([]string, 0, target)
	for i := 0; i < gap; i++ {
		out = append(out, "")
	}
	out = append(out, lines...)
	for i := 0; i < middle; i++ {
		out = append(out, "")
	}
	out = append(out, notices...)
	return strings.Join(out, "\n")
}

// emptyState is the opening screen: the cherry tree and the name, then startup
// notices at the bottom. The tree needs room and colour; without them only the
// name stays. The status bar on the composer shows model, folder and branch.
func (m model) emptyState(width int) string {
	rows := maxInt(1, m.emptyStateRows())
	notices := m.startupNoticeLines(width)
	var lines []string
	if spare := rows - len(notices) - sakuraTreeRows - 2; spare >= 0 && width >= sakuraTreeWidth+2 && !m.workingWordAscii() {
		indent := strings.Repeat(" ", (width-sakuraTreeWidth)/2)
		lines = make([]string, spare/2, rows)
		for _, line := range m.sakuraTree() {
			lines = append(lines, indent+line)
		}
		lines = append(lines, "", centerLine(m.brandLine(), width))
		for len(lines) < rows-len(notices) {
			lines = append(lines, "")
		}
	} else {
		lines = []string{"", "  " + m.brandLine(), ""}
	}
	lines = append(lines, notices...)
	if len(lines) > rows {
		// Notices carry actionable text; the name is what gives way.
		lines = lines[len(lines)-rows:]
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	for index := range lines {
		lines[index] = fitStyledLine(lines[index], width)
	}
	return strings.Join(lines, "\n")
}

func (m model) brandLine() string {
	line := sakuraTheme.accent.Render(brandTitleGlyph + " " + brandTitleName)
	if version := displayVersion(m.appVersion); version != "" {
		line += " " + sakuraTheme.faint.Render(version)
	}
	return line
}

// Wordmark is the unstyled name printed by `sakura --version`.
func Wordmark() string { return brandTitleGlyph + " " + brandTitleName }

func displayVersion(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return ""
	}
	if version[0] >= '0' && version[0] <= '9' {
		return "v" + version
	}
	return version
}

func styledBlock(width int, lines []string, borderStyle lipgloss.Style) string {
	return styledBlockFill(width, lines, borderStyle, lipgloss.NewStyle())
}

func styledBlockFill(width int, lines []string, borderStyle lipgloss.Style, fill lipgloss.Style) string {
	if width < 4 {
		width = 4
	}

	if widthTier(width) == tierTiny {
		rule := borderStyle.Render(strings.Repeat("─", width))
		body := make([]string, 0, len(lines)+2)
		body = append(body, rule)
		for _, line := range lines {
			body = append(body, fitStyledLine(line, width))
		}
		body = append(body, rule)
		return strings.Join(body, "\n")
	}

	rule := strings.Repeat("─", width-2)
	top := borderStyle.Render("╭" + rule + "╮")
	bottom := borderStyle.Render("╰" + rule + "╯")
	body := make([]string, 0, len(lines)+2)
	body = append(body, top)
	for _, line := range lines {
		available := width - 4
		fitted := fitStyledLine(line, available)
		pad := fill.Render(strings.Repeat(" ", maxInt(0, available-lipgloss.Width(fitted))))
		body = append(body, borderStyle.Render("│ ")+fitted+pad+borderStyle.Render(" │"))
	}
	body = append(body, bottom)
	return strings.Join(body, "\n")
}

func middleTruncate(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	if limit <= 3 {
		return truncateRunes(value, limit)
	}
	keep := limit - 1
	front := keep / 2
	back := keep - front
	return string(runes[:front]) + "…" + string(runes[len(runes)-back:])
}

func joinHeaderLine(left string, right string, width int) string {
	if right == "" {
		gap := width - lipgloss.Width(left)
		if gap <= 0 {
			return left
		}
		return left + strings.Repeat(" ", gap)
	}
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		return left + "  " + right
	}
	return left + strings.Repeat(" ", gap) + right
}

func centerLine(line string, width int) string {
	return strings.Repeat(" ", maxInt(0, (width-lipgloss.Width(line))/2)) + line
}

func rightAlignedLine(line string, width int) string {
	padding := width - lipgloss.Width(line)
	if padding < 0 {
		padding = 0
	}
	return strings.Repeat(" ", padding) + line
}

func indentBlock(block string, spaces int) string {
	if spaces <= 0 {
		return block
	}

	prefix := strings.Repeat(" ", spaces)
	lines := strings.Split(block, "\n")
	for index, line := range lines {
		lines[index] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func fitStyledLine(line string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(line) <= width {
		return line
	}
	return truncateStyledLine(line, width)
}

func truncateStyledLine(line string, width int) string {
	const resetANSI = "\x1b[0m"

	ellipsis := "…"
	ellipsisWidth := lipgloss.Width(ellipsis)
	if width <= ellipsisWidth {
		return ellipsis
	}

	targetWidth := width - ellipsisWidth
	usedWidth := 0
	sawANSI := false
	openLink := false

	var builder strings.Builder
	for index := 0; index < len(line); {
		if line[index] == '\x1b' {
			end := ansiSequenceEnd(line, index)
			if end > index {
				sequence := line[index:end]
				builder.WriteString(sequence)
				sawANSI = true
				if strings.HasPrefix(sequence, "\x1b]8;") {
					openLink = sequence != "\x1b]8;;\x1b\\" && sequence != "\x1b]8;;\a"
				}
				index = end
				continue
			}
		}

		glyph, size := utf8.DecodeRuneInString(line[index:])
		if glyph == utf8.RuneError && size == 0 {
			break
		}

		glyphWidth := lipgloss.Width(string(glyph))
		if usedWidth+glyphWidth > targetWidth {
			break
		}
		builder.WriteString(line[index : index+size])
		usedWidth += glyphWidth
		index += size
	}

	if openLink {
		builder.WriteString("\x1b]8;;\x1b\\")
	}
	builder.WriteString(ellipsis)
	if sawANSI {
		builder.WriteString(resetANSI)
	}
	return builder.String()
}

func ansiSequenceEnd(value string, start int) int {
	if start >= len(value) || value[start] != '\x1b' {
		return start
	}
	index := start + 1
	if index >= len(value) {
		return index
	}

	return ansiPayloadEnd(value, index+1, value[index])
}

func ansiPayloadEnd(value string, index int, introducer byte) int {
	switch introducer {
	case '[':
		for ; index < len(value); index++ {
			if value[index] >= 0x40 && value[index] <= 0x7e {
				return index + 1
			}
		}
		return len(value)
	case ']', 'P', 'X', '^', '_': // OSC, DCS, SOS, PM, APC
		for index < len(value) {
			// Only OSC accepts BEL instead of a string terminator.
			if introducer == ']' && value[index] == '\a' {
				return index + 1
			}
			if strings.HasPrefix(value[index:], "\x1b\\") || strings.HasPrefix(value[index:], "\u009c") {
				return index + 2
			}
			if value[index] == 0x9c {
				return index + 1
			}
			if value[index] >= 0x80 {
				_, size := utf8.DecodeRuneInString(value[index:])
				if size <= 0 {
					size = 1
				}
				index += size
				continue
			}
			index++
		}
		return len(value)
	default:
		if introducer < 0x20 || introducer > 0x2f {
			return index
		}
		for ; index < len(value); index++ {
			if value[index] < 0x20 || value[index] > 0x2f {
				break
			}
		}
		if index < len(value) && value[index] >= 0x30 && value[index] <= 0x7e {
			return index + 1
		}
		return index
	}
}

func chatWidth(width int) int {
	if width <= 0 {
		return defaultStartupWidth
	}
	if width < 24 {
		return 24
	}
	return width
}

func normalizedStartupHeight(height int) int {
	if height <= 0 {
		return defaultStartupHeight
	}
	if height < 18 {
		return 18
	}
	return height
}

func clamp(value int, minimum int, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}

func minInt(left int, right int) int {
	if left < right {
		return left
	}
	return right
}
