package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"sakura/internal/i18n"
	"sakura/internal/providerconnect"
)

const (
	providerPanelMaxWidth   = 92
	providerPanelMinWidth   = 56
	providerPanelMaxVisible = 10
)

func (m model) providerPanelOverlay(width int) string {
	state := m.providerPanel
	if state == nil {
		return ""
	}
	if width <= 0 {
		width = defaultStartupWidth
	}
	overlayWidth := minInt(width, providerPanelMaxWidth)
	if overlayWidth < providerPanelMinWidth {
		overlayWidth = width
	}
	inner := maxInt(1, overlayWidth-4)
	title := i18n.T("tui.final.providerView.connectTitle")
	var lines []string
	var footer string
	switch state.step {
	case providerStepManage:
		title = i18n.T("tui.final.provider.title")
		lines, footer = m.providerManageLines(inner)
	case providerStepChoose:
		lines, footer = state.chooseLines(inner)
	case providerStepInstallConfirm:
		lines, footer = state.installConfirmLines(inner)
	case providerStepBaseURL, providerStepKey, providerStepModel:
		lines, footer = state.inputLines(inner)
	case providerStepKeyWait:
		detail := i18n.T("tui.final.providerView.validating")
		if state.option.Agent {
			detail = i18n.T("tui.final.providerView.checkingClient")
		}
		lines = []string{
			sakuraTheme.ink.Bold(true).Render(i18n.T("tui.final.providerView.connecting", state.option.Name)),
			sakuraTheme.faint.Render(detail),
		}
		footer = i18n.T("tui.final.providerView.cancel")
	}
	if state.err != "" {
		lines = append(lines, "")
		lines = append(lines, providerWrappedLines(state.err, inner, sakuraTheme.red)...)
	}
	lines = append(lines,
		sakuraTheme.line.Render(strings.Repeat("─", inner)),
		fillPaletteLine(sakuraTheme.faint.Render(footer), inner, transparentSurface),
	)
	return centerRenderedBlock(styledBlockFillTitle(overlayWidth, title, lines, sakuraTheme.lineStrong, lipgloss.NewStyle()), width)
}

func providerWrappedLines(text string, width int, style lipgloss.Style) []string {
	wrapped := wrapPlainText(text, width)
	lines := make([]string, 0, len(wrapped))
	for _, line := range wrapped {
		lines = append(lines, style.Render(line))
	}
	return lines
}

func renderProviderPanelRow(width int, selected bool, label string, badge string, right string) string {
	surface := transparentSurface
	marker := surface(sakuraTheme.faintest).Render("  ")
	if selected {
		surface = sakuraTheme.onSel
		marker = surface(sakuraTheme.accent).Render("› ")
	}
	left := marker + surface(sakuraTheme.ink).Render(label)
	if badge != "" {
		left += surface(sakuraTheme.accent).Render(" · " + badge)
	}
	line := left
	if right != "" {
		rendered := surface(sakuraTheme.faint).Render(right)
		gap := width - lipgloss.Width(left) - lipgloss.Width(rendered)
		line += surface(sakuraTheme.ink).Render(strings.Repeat(" ", maxInt(1, gap))) + rendered
	}
	return fillPaletteLine(line, width, surface)
}

func providerOptionMethods(option providerconnect.Option) string {
	parts := []string{}
	if option.APIKey {
		parts = append(parts, i18n.T("tui.final.provider.methodAPIKey"))
	}
	if option.Agent {
		parts = append(parts, i18n.T("tui.final.provider.methodAccount"))
	}
	if option.CustomBaseURL {
		parts = append(parts, i18n.T("tui.final.providerView.ownURL"))
	}
	return strings.Join(parts, " · ")
}

func providerOptionDetail(option providerconnect.Option) (string, lipgloss.Style) {
	return "", sakuraTheme.faint
}

func renderProviderSearchLine(query string, width int) string {
	prompt := sakuraTheme.userPrompt.Render(i18n.T("tui.final.providerView.searchPrompt"))
	if strings.TrimSpace(query) == "" {
		return fitStyledLine(prompt+sakuraTheme.faint.Render(i18n.T("tui.final.providerView.searchPlaceholder")), width)
	}
	return fitStyledLine(prompt+sakuraTheme.ink.Render(query), width)
}

func (state *providerPanelState) chooseLines(inner int) ([]string, string) {
	options := state.filteredOptions()
	lines := []string{
		sakuraTheme.ink.Bold(true).Render(i18n.T("tui.final.providerView.choose")),
		renderProviderSearchLine(state.query, inner),
	}
	if len(options) == 0 {
		lines = append(lines, sakuraTheme.faint.Render(i18n.T("tui.final.providerView.noneFound")))
	} else {
		state.choice = clampInt(state.choice, 0, len(options)-1)
		visible := minInt(providerPanelMaxVisible, len(options))
		start := selectableListStart(len(options), visible, state.choice)
		for index := start; index < start+visible; index++ {
			option := options[index]
			badge := ""
			if option.Recommended {
				badge = i18n.T("tui.final.providerView.recommended")
			}
			right := providerOptionMethods(option)
			if option.Agent {
				st := providerconnect.StateMissing
				if state.agentStates != nil {
					if s, ok := state.agentStates[option.CatalogID]; ok {
						st = s
					}
				}
				right = agentStateLabel(st)
			}
			lines = append(lines, renderProviderPanelRow(inner, index == state.choice, option.Name, badge, right))
		}
		if more := len(options) - (start + visible); more > 0 {
			lines = append(lines, sakuraTheme.faint.Render(i18n.T("tui.final.providerView.more", strconv.Itoa(more))))
		}
		if detail, style := providerOptionDetail(options[state.choice]); detail != "" {
			lines = append(lines, "")
			lines = append(lines, providerWrappedLines(detail, inner, style)...)
		}
	}
	footer := i18n.T("tui.final.providerView.footerChoose")
	if state.fromManage {
		footer = i18n.T("tui.final.providerView.footerBack")
	}
	return lines, footer
}

func (state *providerPanelState) installConfirmLines(inner int) ([]string, string) {
	lines := []string{
		sakuraTheme.ink.Bold(true).Render(i18n.T("tui.final.providerView.installQuestion", state.installOption.Name)),
	}
	lines = append(lines, providerWrappedLines(i18n.T("tui.final.providerView.willRun"), inner, sakuraTheme.faint)...)
	lines = append(lines, providerWrappedLines(state.installCommand, inner, sakuraTheme.ink)...)
	lines = append(lines, "")
	lines = append(lines, providerWrappedLines(i18n.T("tui.final.providerView.outputTerminal"), inner, sakuraTheme.faint)...)
	return lines, i18n.T("tui.final.providerView.footerInstall")
}

func providerInputTail(value string, width int) string {
	if lipgloss.Width(value) <= width {
		return value
	}
	runes := []rune(value)
	for len(runes) > 0 && lipgloss.Width(string(runes))+1 > width {
		runes = runes[1:]
	}
	return "…" + string(runes)
}

func (state *providerPanelState) inputLines(inner int) ([]string, string) {
	lines := []string{}
	if state.fallback != "" {
		lines = append(lines, providerWrappedLines(state.fallback, inner, sakuraTheme.amber)...)
		lines = append(lines, "")
	}
	var intro, prompt, value, placeholder, note string
	switch state.step {
	case providerStepBaseURL:
		intro = i18n.T("tui.final.providerView.baseURLIntro", state.option.Name)
		prompt = i18n.T("tui.final.providerView.baseURLPrompt")
		value = state.baseURL
		placeholder = firstNonEmptyString(state.option.DefaultBaseURL, i18n.T("tui.final.providerView.exampleURL"))
	case providerStepModel:
		intro = i18n.T("tui.final.providerView.modelIntro", state.option.Name)
		prompt = i18n.T("tui.final.providerView.modelPrompt")
		value = state.modelID
		placeholder = i18n.T("tui.final.providerView.modelPlaceholder")
	default:
		intro = i18n.T("tui.final.providerView.keyIntro", state.option.Name)
		prompt = i18n.T("tui.final.providerView.keyPrompt")
		value = maskedProviderWizardKey(state.key)
		placeholder = i18n.T("tui.final.providerView.keyPlaceholder")
		note = i18n.T("tui.final.providerView.keyNote")
	}
	lines = append(lines, providerWrappedLines(intro, inner, sakuraTheme.ink)...)
	promptText := sakuraTheme.userPrompt.Render(prompt)
	available := maxInt(1, inner-lipgloss.Width(promptText)-1)
	input := promptText + sakuraTheme.accent.Render("▌") + sakuraTheme.faint.Render(placeholder)
	if value != "" {
		input = promptText + sakuraTheme.ink.Render(providerInputTail(value, available)) + sakuraTheme.accent.Render("▌")
	}
	lines = append(lines, "", fitStyledLine(input, inner))
	if note != "" {
		lines = append(lines, "")
		lines = append(lines, providerWrappedLines(note, inner, sakuraTheme.faint)...)
	}
	footer := i18n.T("tui.final.providerView.footerConnect")
	if state.step == providerStepBaseURL && state.option.APIKey {
		footer = i18n.T("tui.final.providerView.footerContinue")
	}
	return lines, footer
}

func padProviderCell(value string, width int) string {
	if lipgloss.Width(value) > width {
		return truncateDisplayWidth(value, width)
	}
	return value + strings.Repeat(" ", width-lipgloss.Width(value))
}

func providerStateStyle(state providerconnect.State) lipgloss.Style {
	switch state {
	case providerconnect.StateConnected:
		return sakuraTheme.green
	case providerconnect.StateInstalled:
		return sakuraTheme.amber
	case providerconnect.StateExpired:
		return sakuraTheme.amber
	case providerconnect.StateBindingError:
		return sakuraTheme.red
	default:
		return sakuraTheme.faint
	}
}

func (m model) providerManageLines(inner int) ([]string, string) {
	state := m.providerPanel
	lines := []string{}
	footer := i18n.T("tui.final.providerView.footerManage")
	switch {
	case state.loading:
		lines = append(lines, sakuraTheme.faint.Render(i18n.T("tui.final.providerView.loading")))
		footer = i18n.T("tui.final.providerView.footerConnectClose")
	case len(state.rows) == 0:
		lines = append(lines, providerWrappedLines(i18n.T("tui.final.providerView.noneConnected"), inner, sakuraTheme.faint)...)
		footer = i18n.T("tui.final.providerView.footerConnectClose")
	default:
		state.rowIndex = clampInt(state.rowIndex, 0, len(state.rows)-1)
		nameWidth := 0
		for _, row := range state.rows {
			nameWidth = maxInt(nameWidth, lipgloss.Width(providerStatusLabel(row)))
		}
		nameWidth = minInt(nameWidth, 24)
		visible := minInt(providerPanelMaxVisible, len(state.rows))
		start := selectableListStart(len(state.rows), visible, state.rowIndex)
		for index := start; index < start+visible; index++ {
			lines = append(lines, m.renderProviderStatusRow(inner, index == state.rowIndex, state.rows[index], nameWidth))
		}
		if more := len(state.rows) - (start + visible); more > 0 {
			lines = append(lines, sakuraTheme.faint.Render(i18n.T("tui.final.providerView.more", strconv.Itoa(more))))
		}
		if row, ok := state.currentRow(); ok && strings.TrimSpace(row.Detail) != "" {
			lines = append(lines, "")
			lines = append(lines, providerWrappedLines(row.Detail, inner, sakuraTheme.faint)...)
		}
	}
	if state.confirming {
		if row, ok := state.currentRow(); ok {
			lines = append(lines, "")
			lines = append(lines, providerWrappedLines(i18n.T("tui.final.providerView.disconnectQuestion", providerStatusLabel(row)), inner, sakuraTheme.red)...)
		}
		footer = i18n.T("tui.final.providerView.footerDisconnect")
	}
	if state.status != "" {
		lines = append(lines, "")
		lines = append(lines, providerWrappedLines(state.status, inner, sakuraTheme.accent)...)
	}
	return lines, footer
}

func (m model) renderProviderStatusRow(width int, selected bool, row providerconnect.ProviderStatus, nameWidth int) string {
	surface := transparentSurface
	marker := surface(sakuraTheme.faintest).Render("  ")
	if selected {
		surface = sakuraTheme.onSel
		marker = surface(sakuraTheme.accent).Render("› ")
	}
	separator := surface(sakuraTheme.faint).Render(" · ")
	segments := []string{
		surface(sakuraTheme.faint).Render(providerMethodLabel(row.Method)),
		surface(providerStateStyle(row.State)).Render(providerStateLabel(row.State)),
	}
	if model := strings.TrimSpace(row.Model); model != "" {
		segments = append(segments, surface(sakuraTheme.faint).Render(model))
	}
	line := marker + surface(sakuraTheme.ink).Render(padProviderCell(providerStatusLabel(row), nameWidth)) + surface(sakuraTheme.ink).Render("  ") + strings.Join(segments, separator)
	if m.isActiveProfileName(row.Name) && !m.activeProviderDisconnected {
		line += surface(sakuraTheme.accent).Render(i18n.T("tui.final.providerView.active"))
	}
	return fillPaletteLine(line, width, surface)
}
