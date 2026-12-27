package tui

import (
	"strings"

	"sakura/internal/i18n"
)

func (m model) toggleDetailedTranscript() model {
	m.transcriptDetailed = !m.transcriptDetailed
	m.clearSuggestions()
	if m.fileView.active {
		m = m.exitFileView()
	}
	m.picker = nil
	return m
}

func (m model) detailedTranscriptView() string {
	width := chatWidth(m.width)
	items := m.transcriptBodyItems(width, "", true)

	header := detailedTranscriptHeader(width) + "\n" + sakuraTheme.line.Render(strings.Repeat("-", width))
	footer := m.detailedTranscriptFooter(width)

	if m.altScreen && m.height > 0 {
		return m.scrollableTranscriptItemsView(header, items, footer, width, "", true)
	}
	layout := layoutTranscriptBodyItems(items)
	return header + "\n" + layout.String() + "\n" + footer
}

func (m model) detailedTranscriptFooter(width int) string {
	if banner := m.updateBannerLine(width); banner != "" {
		return banner
	}
	if copyStatus := strings.TrimSpace(m.copyStatus); copyStatus != "" {
		return rightAlignedLine(sakuraTheme.ink.Render(copyStatus), width)
	}

	detailKey := labelOr(m.keyBindings.toggleDetailed, "Ctrl+O")
	hint := sakuraTheme.faint.Render(i18n.T("tui.notice.transcript.detailedFooter", detailKey))
	if jt := m.jumpToBottomHint(); jt != "" {
		return fitStyledLine(joinHeaderLine(hint, jt, width), width)
	}
	return fitStyledLine(hint, width)
}

func detailedTranscriptHeader(width int) string {
	title := sakuraTheme.ink.Bold(true).Render(i18n.T("tui.notice.transcript.detailedTitle"))
	hint := sakuraTheme.faint.Render(i18n.T("tui.notice.transcript.detailedHint"))
	return fitStyledLine(joinHeaderLine(title, hint, width), width)
}
