package tui

import (
	"math"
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

	petalFrameInterval = 120 * time.Millisecond
	// petalWarmupFrame shifts the scene forward so the start screen opens
	// with petals already in the air instead of a bare tree.
	petalWarmupFrame = 240
	// petalSpawnSpacing is how much cumulative wind shakes one petal loose:
	// a gust releases petals faster than a calm, not just pushes them.
	petalSpawnSpacing = 5.0
	// petalRestFrames is how long a landed petal lies on the ground before
	// it fades out of the scene.
	petalRestFrames = 16
	// petalDriftScale turns integrated wind into columns of sideways travel.
	petalDriftScale = 0.35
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

type petalMsg struct{ seq int }

func petalCmd(seq int) tea.Cmd {
	return tea.Tick(petalFrameInterval, func(time.Time) tea.Msg { return petalMsg{seq: seq} })
}

// startPetals (re)starts the wind. Bumping the sequence retires any tick
// still in flight, so there is never more than one loop running.
func (m model) startPetals() (model, tea.Cmd) {
	if m.reducedMotion || !m.terminalFocused || !m.transcriptEmpty() {
		return m, nil
	}
	m.petalSeq++
	return m, petalCmd(m.petalSeq)
}

// handlePetals advances the wind one frame. It only ticks while the start
// screen is actually being looked at: blur, a started conversation or
// reduced motion stops the loop and costs nothing from then on.
func (m model) handlePetals(msg petalMsg) (tea.Model, tea.Cmd) {
	if msg.seq != m.petalSeq {
		return m, nil
	}
	if m.reducedMotion || !m.terminalFocused || !m.transcriptEmpty() {
		m.petalSeq++
		return m, nil
	}
	m.petalFrame++
	return m, petalCmd(m.petalSeq)
}

// windAt is the wind strength at a frame: two slow sines over a base breeze,
// so gusts build and die away over roughly twenty seconds, with smaller
// ripples inside them. Always positive; the wind only ever blows right.
func windAt(frame float64) float64 {
	return 0.70 +
		0.30*math.Sin(2*math.Pi*frame/173) +
		0.18*math.Sin(2*math.Pi*frame/61+1.7)
}

// windIntegral is ∫windAt from frame 0, in closed form. Petals are released
// per unit of it and drift by it, which keeps the whole scene a pure
// function of the frame number.
func windIntegral(frame float64) float64 {
	return 0.70*frame -
		0.30*173/(2*math.Pi)*(math.Cos(2*math.Pi*frame/173)-1) -
		0.18*61/(2*math.Pi)*(math.Cos(2*math.Pi*frame/61+1.7)-math.Cos(1.7))
}

// petalSpawnFrame inverts windIntegral: the frame at which cumulative wind
// shook petal number k loose. Newton steps from a mean-wind guess converge
// in a few iterations because the wind never drops near zero.
func petalSpawnFrame(k int) float64 {
	target := float64(k) * petalSpawnSpacing
	frame := target / 0.70
	for range 5 {
		frame -= (windIntegral(frame) - target) / windAt(frame)
	}
	return frame
}

// petalHash is a small deterministic mixer so each petal keeps its own
// birthplace, fall speed and sway phase without any stored state.
func petalHash(k, salt int) int {
	x := uint32(k)*2654435761 ^ uint32(salt)*40503
	x ^= x >> 13
	x *= 0x5bd1e995
	x ^= x >> 15
	return int(x >> 8)
}

// petalSpawnPoints are the empty cells touching the canopy: petals are born
// visible at its edge instead of hidden inside the blossom mass.
var petalSpawnPoints = func() [][2]int {
	blossom := func(pixelRow, column int) bool {
		if pixelRow < 0 || pixelRow >= len(sakuraTreePixels) || column < 0 || column >= sakuraTreeWidth {
			return false
		}
		switch sakuraTreePixels[pixelRow][column] {
		case 'w', 'p', 'q', 'r':
			return true
		}
		return false
	}
	var points [][2]int
	for row := 0; row < sakuraTreeRows-4; row++ {
		for column := 0; column < sakuraTreeWidth; column++ {
			if sakuraTreePixels[2*row][column] != '.' || sakuraTreePixels[2*row+1][column] != '.' {
				continue
			}
			touching := false
			for pixelRow := 2*row - 1; pixelRow <= 2*row+2 && !touching; pixelRow++ {
				for near := column - 1; near <= column+1; near++ {
					if blossom(pixelRow, near) {
						touching = true
						break
					}
				}
			}
			if touching {
				points = append(points, [2]int{column, row})
			}
		}
	}
	return points
}()

type petalState struct {
	column, row int
	glyph       string
	color       byte
	resting     bool
}

// petalsAt places every petal alive at a frame. A petal is born at the
// canopy edge when the cumulative wind reaches its number, flutters down
// while the wind carries it sideways, rests on the ground a moment, then
// is gone — the next gust brings more.
func petalsAt(frame int) []petalState {
	const groundRow = sakuraTreeRows - 1
	now := float64(frame + petalWarmupFrame)
	latest := int(math.Floor(windIntegral(now) / petalSpawnSpacing))
	var petals []petalState
	for k := latest; k > latest-64; k-- {
		spawn := petalSpawnFrame(k)
		age := now - spawn
		fall := float64(42 + petalHash(k, 1)%29) // 5–8.5s in the air
		if age < 0 || age > fall+petalRestFrames {
			continue
		}
		origin := petalSpawnPoints[petalHash(k, 2)%len(petalSpawnPoints)]
		phase := float64(petalHash(k, 3)%628) / 100
		progress := math.Min(age/fall, 1)
		resting := age >= fall

		// Sideways: the wind integral over the flight, plus a sway that
		// grows as the petal leaves the canopy and settles after landing.
		drift := petalDriftScale * (windIntegral(spawn+math.Min(age, fall)) - windIntegral(spawn))
		sway := math.Sin(math.Min(age, fall)*0.21+phase) * 1.7 * math.Min(progress*3, 1)
		if resting {
			sway *= 1 - (age-fall)/petalRestFrames
		}
		column := int(math.Round(float64(origin[0]) + drift + sway))
		if column < 0 || column >= sakuraTreeWidth {
			continue // blown out of the scene
		}
		rowFloat := float64(origin[1]) + float64(groundRow-origin[1])*progress +
			math.Sin(age*0.30+phase)*0.35*(1-progress)
		row := int(math.Round(rowFloat))
		row = maxInt(0, minInt(row, groundRow))

		glyph := []string{"•", "·", "‚"}[(k+int(age)/4)%3]
		if resting {
			glyph = "·"
		}
		petals = append(petals, petalState{
			column:  column,
			row:     row,
			glyph:   glyph,
			color:   "pq"[(k+int(age)/7)%2],
			resting: resting,
		})
	}
	return petals
}

// sakuraTree draws the tree and its petals, one string per text row.
func (m model) sakuraTree() []string {
	colors := sakuraTreeDark
	if !m.hasDarkBg {
		colors = sakuraTreeLight
	}
	frame := m.petalFrame
	if m.reducedMotion {
		frame = 0 // a still scene: petals frozen mid-air
	}
	petals := map[[2]int]petalState{}
	for _, petal := range petalsAt(frame) {
		petals[[2]int{petal.column, petal.row}] = petal
	}
	// In a strong gust a few blossom pixels catch the light, so the canopy
	// itself seems to stir. Sparse and slow enough to read as shimmer.
	gusting := !m.reducedMotion && windAt(float64(frame+petalWarmupFrame)) > 0.95
	shimmer := func(pixel byte, pixelRow, column int) byte {
		if !gusting || (column*31+pixelRow*17+frame/2)%29 != 0 {
			return pixel
		}
		switch pixel {
		case 'r':
			return 'q'
		case 'q':
			return 'p'
		case 'p':
			return 'w'
		}
		return pixel
	}

	lines := make([]string, sakuraTreeRows)
	for row := range lines {
		upper, lower := sakuraTreePixels[2*row], sakuraTreePixels[2*row+1]
		cell := func(column int) (byte, byte) {
			return shimmer(upper[column], 2*row, column), shimmer(lower[column], 2*row+1, column)
		}
		var line strings.Builder
		for column := 0; column < sakuraTreeWidth; {
			top, bottom := cell(column)
			if top == '.' && bottom == '.' {
				if petal, ok := petals[[2]int{column, row}]; ok {
					style := lipgloss.NewStyle().Foreground(lipgloss.Color(colors[petal.color]))
					line.WriteString(style.Render(petal.glyph))
				} else {
					line.WriteByte(' ')
				}
				column++
				continue
			}
			end := column + 1
			for end < sakuraTreeWidth {
				if nextTop, nextBottom := cell(end); nextTop != top || nextBottom != bottom {
					break
				}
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
