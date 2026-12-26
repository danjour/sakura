package tui

import (
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"sakura/internal/i18n"
)

const (
	workingStatusText        = "Trabalhando"
	workingDriveStep         = 90 * time.Millisecond
	workingDriveCycle        = 1200 * time.Millisecond
	workingDriveBrightWindow = 80 * time.Millisecond
	workingDriveSoftWindow   = 200 * time.Millisecond
	workingDriveDimWindow    = 430 * time.Millisecond
)

var workingStatusWords = []string{
	"Trabalhando",
	"Florescendo",
	"Lapidando",
	"Cozinhando 🔥",
	"Pensando",
	"Dando um jeito",
	"No capricho",
	"Fuçando",
	"Caprichando",
}

var workingStatusWordKeys = []i18n.Key{
	i18n.KeyTUIWorkingWord0,
	i18n.KeyTUIWorkingWord1,
	i18n.KeyTUIWorkingWord2,
	i18n.KeyTUIWorkingWord3,
	i18n.KeyTUIWorkingWord4,
	i18n.KeyTUIWorkingWord5,
	i18n.KeyTUIWorkingWord6,
	i18n.KeyTUIWorkingWord7,
	i18n.KeyTUIWorkingWord8,
}

const workingWordSwapInterval = 3 * time.Second

const (
	workingFireWord      = "Cozinhando 🔥"
	workingFireWordAscii = "Cozinhando"
)

func workingWordStartIndex(startedAt time.Time, runID int) int {
	n := len(workingStatusWords)
	if n == 0 {
		return 0
	}
	if startedAt.IsZero() {
		return 0
	}
	seed := startedAt.UnixNano() + int64(runID)
	index := int(seed % int64(n))
	if index < 0 {
		index += n
	}
	return index
}

func (m model) workingStatusWord() string {
	if m.reducedMotion {
		return i18n.T(i18n.KeyTUIWorkingWorking)
	}
	n := len(workingStatusWords)
	if n == 0 {
		return i18n.T(i18n.KeyTUIWorkingWorking)
	}
	seed := m.workingWordSeed
	if seed < 0 || seed >= n {
		seed = 0
	}
	slot := 0
	if !m.turnStartedAt.IsZero() && m.now != nil {
		elapsed := m.activeTurnElapsed(m.turnStartedAt)
		if elapsed < 0 {
			elapsed = 0
		}
		slot = int(elapsed / workingWordSwapInterval)
	}
	index := (seed + slot) % n
	word := workingStatusWords[index]
	if m.workingWordAscii() && word == workingFireWord {
		return i18n.T(i18n.KeyTUIWorkingFireASCII)
	}
	return i18n.T(workingStatusWordKeys[index])
}

func (m model) workingWordAscii() bool {
	return m.noColor || lipgloss.Writer.Profile == colorprofile.Ascii
}

type workingLabelCacheKey struct {
	phase   int
	word    string
	profile colorprofile.Profile
}

var workingLabelCache = map[workingLabelCacheKey]string{}

func clearWorkingLabelCache() {
	workingLabelCache = map[workingLabelCacheKey]string{}
}

func workingLabelCachePhases() int {
	n := int(workingDriveCycle / activeAnimationFrameInterval)
	if n < 1 {
		return 1
	}
	return n
}

type workingDriveLevel uint8

const (
	workingDriveIdle workingDriveLevel = iota
	workingDriveDim
	workingDriveSoft
	workingDriveBright
)

// workingBloom opens and closes a blossom once per shimmer cycle. The full
// flower is not ✿, which stays reserved for the name.
var workingBloom = [...]string{"·", "✢", "✽", "❀", "❀", "❀", "✽", "✢"}

func (m model) workingStatusIndicator() string {
	if m.reducedMotion {
		return ""
	}
	age := time.Duration(maxInt(0, m.spinnerPhase)) * activeAnimationFrameInterval % workingDriveCycle
	glyph := workingBloom[int(age*time.Duration(len(workingBloom))/workingDriveCycle)]
	style := sakuraTheme.petal
	if glyph == "❀" {
		style = sakuraTheme.accent
	}
	return style.Render(glyph) + " "
}

func (m model) workingStatusLabel() string {
	if m.reducedMotion {
		return sakuraTheme.ink.Render(i18n.T(i18n.KeyTUIWorkingWorking))
	}

	word := m.workingStatusWord()
	phase := m.spinnerPhase
	if phase < 0 {
		phase = 0
	}
	key := workingLabelCacheKey{phase: phase % workingLabelCachePhases(), word: word, profile: lipgloss.Writer.Profile}
	if cached, ok := workingLabelCache[key]; ok {
		return cached
	}

	var out strings.Builder
	out.Grow(len(word) * 12)
	start := 4 * workingDriveStep
	for index, char := range []rune(word) {
		if char == '🔥' {
			out.WriteString(string(char))
			continue
		}
		delay := start + time.Duration(index)*workingDriveStep
		out.WriteString(workingDriveStyle(workingDriveLevelAt(m.spinnerPhase, delay)).Render(string(char)))
	}
	rendered := out.String()
	workingLabelCache[key] = rendered
	return rendered
}

func workingDriveLevelAt(phase int, delay time.Duration) workingDriveLevel {
	if phase < 0 {
		phase = 0
	}
	age := time.Duration(phase)*activeAnimationFrameInterval - delay
	age %= workingDriveCycle
	if age < 0 {
		age += workingDriveCycle
	}
	switch {
	case age < workingDriveBrightWindow:
		return workingDriveBright
	case age < workingDriveSoftWindow:
		return workingDriveSoft
	case age < workingDriveDimWindow:
		return workingDriveDim
	default:
		return workingDriveIdle
	}
}

func workingDriveStyle(level workingDriveLevel) lipgloss.Style {
	switch level {
	case workingDriveBright:
		return sakuraTheme.accent
	case workingDriveSoft:
		return sakuraTheme.petal
	case workingDriveDim:
		return sakuraTheme.muted
	default:
		return sakuraTheme.faint
	}
}
