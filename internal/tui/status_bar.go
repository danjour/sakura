package tui

import (
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"

	"sakura/internal/i18n"
)

const statusSeparator = " › "

// titleBarRows is the height of titleBar, which only inline mode prints; the
// full-screen view has no header.
const titleBarRows = 2

func (m model) titleBar(width int) string {
	return fitStyledLine(m.brandLine(), width) + "\n"
}

// barSegment is one status bar field. When the bar is too narrow the segment
// with the highest drop goes first; zero never goes.
type barSegment struct {
	text string
	drop int
}

func joinBar(segments []barSegment) string {
	parts := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment.text != "" {
			parts = append(parts, segment.text)
		}
	}
	return strings.Join(parts, sakuraTheme.line.Render(statusSeparator))
}

// barPath keeps the last two folders, which is what tells projects apart.
func barPath(cwd string) string {
	short := filepath.ToSlash(shortenPath(cwd))
	parts := strings.Split(strings.Trim(short, "/"), "/")
	if len(parts) > 2 {
		short = strings.Join(parts[len(parts)-2:], "/")
	}
	return truncateDisplayWidth(short, 40)
}

// fitBar removes the most expendable segments until both sides fit in width.
func fitBar(left, right []barSegment, width int) (string, string) {
	for {
		l, r := joinBar(left), joinBar(right)
		gap := 0
		if r != "" {
			gap = 2
		}
		if lipgloss.Width(l)+gap+lipgloss.Width(r) <= width {
			return l, r
		}
		var victim *barSegment
		for _, side := range [][]barSegment{left, right} {
			for i := range side {
				if side[i].text != "" && side[i].drop > 0 && (victim == nil || side[i].drop > victim.drop) {
					victim = &side[i]
				}
			}
		}
		if victim == nil {
			return fitStyledLine(l, width), ""
		}
		victim.text = ""
	}
}

// statusBar returns the fitted left and right halves of the status bar.
func (m model) statusBar(width int) (string, string) {
	btw := ""
	if m.btw.active {
		btw = sakuraTheme.amber.Render("BTW") + sakuraTheme.muted.Render(" · ")
	}
	alert := func(text string) (string, string) {
		return fitStyledLine(btw+sakuraTheme.amber.Render("●")+" "+sakuraTheme.amber.Render(text), width), ""
	}
	switch {
	case m.exitConfirmActive:
		return alert(ctrlCExitConfirmLabel())
	case m.cancelConfirmActive:
		return alert(escCancelConfirmLabel())
	case m.clearConfirmActive:
		return alert(escClearConfirmLabel())
	case m.dictationDownloadActive():
		return fitStyledLine(btw+sakuraTheme.accent.Render("⬇ ")+sakuraTheme.muted.Render(m.dictationDownloadBarText(width, "", btw)), width), ""
	}
	if chip := m.dictationStatusChip(); chip != "" && m.dictation.active() {
		return fitStyledLine(btw+chip, width), ""
	}

	modeText, modeStyle := m.modeLabel()
	modelLabel := displayValue(m.activeModelLabel(), i18n.T(i18n.KeyTUIViewNoModel))
	left := []barSegment{
		{btw + modeStyle.Render(modeText), 0},
		{sakuraTheme.petal.Render(modelLabel), 0},
	}
	if effort := m.statusEffort(); effort != i18n.T("tui.notice.footer.notAvailable") {
		left = append(left, barSegment{sakuraTheme.muted.Render(effort), 4})
	}
	if account := m.accountStatusLabel(); account != "" {
		left = append(left, barSegment{sakuraTheme.muted.Render(i18n.T(i18n.KeyTUIStatuslineAccount, account)), 5})
	}
	if cwd := strings.TrimSpace(m.cwd); cwd != "" {
		left = append(left, barSegment{sakuraTheme.muted.Render(barPath(cwd)), 7})
	}
	if branch := strings.TrimSpace(m.gitBranch); branch != "" {
		left = append(left, barSegment{sakuraTheme.green.Render(truncateDisplayWidth(branch, 24)), 6})
	}
	left = append(left, barSegment{m.titlePRSegment(), 8})
	left = append(left, barSegment{m.voiceModeIndicator(), 3})
	if summary := m.backgroundTerminalSummary(); summary != "" {
		left = append(left, barSegment{sakuraTheme.muted.Render(summary), 3})
	}
	if goal := m.goalFooterSummary(); goal != "" {
		left = append(left, barSegment{sakuraTheme.accent.Render("◎ ") + sakuraTheme.muted.Render(goal), 2})
	}
	if loop := m.loopFooterSummary(); loop != "" {
		left = append(left, barSegment{sakuraTheme.accent.Render("↻ ") + sakuraTheme.muted.Render(loop), 2})
	}

	var right []barSegment
	if rate, live := m.rateText(); rate != "" {
		segment := sakuraTheme.faint.Render(rate)
		if live {
			number, unit, _ := strings.Cut(rate, " ")
			segment = sakuraTheme.accent.Render("● "+number) + sakuraTheme.faint.Render(" "+unit)
		}
		right = append(right, barSegment{segment, 9})
	}
	right = append(right, barSegment{m.contextStatusText(width), 2})
	if data := m.cacheStatusData(); data.hasData {
		cache, _ := cacheStatusSegment(data)
		right = append(right, barSegment{cache, 10})
	}
	return fitBar(left, right, width)
}

// statusLine is the bar as a plain line, for footers that have no composer to
// carry it, or the user's own status line when one is configured.
func (m model) statusLine(width int) string {
	if m.statuslineCfg.IsCustom() {
		return m.statusLineCustom(width)
	}
	left, right := m.statusBar(maxInt(1, width-2))
	if right == "" {
		return fitStyledLine("  "+left, width)
	}
	return fitStyledLine("  "+joinHeaderLine(left, right, width-2), width)
}

// composerTopBorder embeds the status bar in the composer's top border. With a
// custom status line below the composer, the border only names the model.
func (m model) composerTopBorder(width int) string {
	border := sakuraTheme.lineStrong
	if width < 8 {
		return border.Render(strings.Repeat("─", maxInt(0, width)))
	}
	budget := width - 6
	left, right := "", ""
	if m.statuslineCfg.IsCustom() {
		right = sakuraTheme.ink.Render(truncateDisplayWidth(displayValue(m.activeModelLabel(), i18n.T(i18n.KeyTUIViewNoModel)), budget))
	} else {
		left, right = m.statusBar(budget)
	}
	pad := func(text string) string {
		if text == "" {
			return ""
		}
		return " " + text + " "
	}
	left, right = pad(left), pad(right)
	rule := strings.Repeat("─", maxInt(0, width-4-lipgloss.Width(left)-lipgloss.Width(right)))
	return border.Render("╭─") + left + border.Render(rule) + right + border.Render("─╮")
}
