package tui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// sakuraTreePixels is the start screen's cherry tree. Two pixel rows make one
// text row. w/p/q/r are blossom from light to deep, g leaf, b/B bark.
var sakuraTreePixels = strings.Fields(`
....................w...www.wpppwppw........................
....................wwwpwwpwpppwppwp.wpp....................
...............w....pwwpwwpwppwwpppppp.q....................
............w.ww.wwwpwpppppppppqpppqpwqwwwwwpw.pp...........
..........wwwpwwwwpwpppppppppqppppppwwwwwwwwwwpp............
...........wwwwpwppppqppqqpqpqprgwppwwppppwppwwppppp........
..........ppppwppppqpqpppppqpqgrqpppwwpppppppqqqpqpq........
.........pwppppqpqpqqqpqwwqwwwwwppwpppqppppqpppqpqqr........
.......ww.pqwqpqpqqpqwqpwpwpwwpwppppppqpqpppqqqqrrqq........
....wwwwwpwpppqpqqqrqqrpwppwpppppppqpqqqqqqqqrwwqwwpwwpp....
....wwpppppppppppqrqqppqbpppppqqqqbqqrqqqqqrqwwwppwppwpppp..
.p.pwpwppwqppqpq.qwrwww.pbqpqqqqqbqrrg..qwrrrwwwwppppppppg..
.wpppwppppqpqqqwwwpwpwpppprqrrrrrr.r..wwwwpwpppppppqppqqqqqr
.ppqpppppqqqqrqpppppppqqqrbBrBbbB.....wpwppppppppqqpqqpqrq..
...ppqpqrrqrrrrpppqpqrrbqr.bBBbB.....pgpqqqqqqrrqqrqqqrqq...
....qqrqrgrqr.....qrrrrrbb.bbbB.......qqqqqqrg..rrrqrrr.r...
.......rr...............bBBBbbBB......bbbq.......r..........
.........................bbBBBBB....bbbB....................
...........................bBBBBB..bbbB.....................
............................bbBBBbbbB.......................
.............................bbbbbB.........................
.............................bbbBB..........................
...........................bbbBB............................
..........................bbbbB.............................
..........................bbbBBB............................
..........................bbbBB.............................
..........................bbbBB.............................
........................bbbbbBB..BB.........................
`)

const (
	sakuraTreeWidth = 60
	sakuraTreeRows  = 14

	petalCount         = 16
	petalFrameInterval = 120 * time.Millisecond
	// petalLastFrame is when every petal has landed; nothing ticks after it.
	petalLastFrame = 64
)

var (
	sakuraTreeDark = map[byte]string{
		'w': "#fde4ec", 'p': "#f7c1d2", 'q': "#e8a0b4", 'r': "#c4708c",
		'g': "#8fb59a", 'b': "#8a6250", 'B': "#5f4238",
	}
	sakuraTreeLight = map[byte]string{
		'w': "#f6bfcf", 'p': "#ec9ab3", 'q': "#d97595", 'r': "#ab4768",
		'g': "#5f9a72", 'b': "#7a5443", 'B': "#553a2f",
	}
)

type petalMsg struct{}

func petalCmd() tea.Cmd {
	return tea.Tick(petalFrameInterval, func(time.Time) tea.Msg { return petalMsg{} })
}

// handlePetals drops the petals one frame. The fall ends by itself, or at once
// when nobody is looking, so an idle start screen costs nothing.
func (m model) handlePetals() (tea.Model, tea.Cmd) {
	m.petalFrame++
	if m.petalFrame >= petalLastFrame || !m.terminalFocused || !m.transcriptEmpty() {
		m.petalFrame = petalLastFrame
		return m, nil
	}
	return m, petalCmd()
}

// petalAt places one petal: it leaves the canopy at its own time, sways on the
// way down and stays where it lands.
func petalAt(index, frame int) (column, row int, visible bool) {
	const canopyRow, groundRow = 8, sakuraTreeRows - 1
	age := frame - (index*7)%32
	if age < 0 {
		return 0, 0, false
	}
	row = minInt(canopyRow+age/(3+index%3), groundRow)
	column = 2 + (index*23)%(sakuraTreeWidth-6) + []int{0, 1, 2, 1}[(row+index)%4]
	return column, row, true
}

// sakuraTree draws the tree and its petals, one string per text row.
func (m model) sakuraTree() []string {
	colors := sakuraTreeDark
	if !m.hasDarkBg {
		colors = sakuraTreeLight
	}
	frame := m.petalFrame
	if m.reducedMotion {
		frame = petalLastFrame
	}
	petals := map[[2]int]int{}
	for index := range petalCount {
		if column, row, ok := petalAt(index, frame); ok {
			petals[[2]int{column, row}] = index
		}
	}

	lines := make([]string, sakuraTreeRows)
	for row := range lines {
		upper, lower := sakuraTreePixels[2*row], sakuraTreePixels[2*row+1]
		var line strings.Builder
		for column := 0; column < sakuraTreeWidth; {
			top, bottom := upper[column], lower[column]
			if top == '.' && bottom == '.' {
				if index, ok := petals[[2]int{column, row}]; ok {
					style := lipgloss.NewStyle().Foreground(lipgloss.Color(colors["pq"[index%2]]))
					line.WriteString(style.Render([]string{"•", "·", "‚"}[index%3]))
				} else {
					line.WriteByte(' ')
				}
				column++
				continue
			}
			end := column + 1
			for end < sakuraTreeWidth && upper[end] == top && lower[end] == bottom {
				end++
			}
			glyph, style := "▀", lipgloss.NewStyle()
			switch {
			case top == '.':
				glyph, style = "▄", style.Foreground(lipgloss.Color(colors[bottom]))
			case bottom == '.':
				style = style.Foreground(lipgloss.Color(colors[top]))
			case top == bottom:
				glyph, style = "█", style.Foreground(lipgloss.Color(colors[top]))
			default:
				style = style.Foreground(lipgloss.Color(colors[top])).Background(lipgloss.Color(colors[bottom]))
			}
			line.WriteString(style.Render(strings.Repeat(glyph, end-column)))
			column = end
		}
		lines[row] = line.String()
	}
	return lines
}
