package tui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
)

func TestSakuraTreeKeepsItsSize(t *testing.T) {
	m := newModel(t.Context(), Options{})
	for frame := 0; frame <= 600; frame += 7 {
		m.petalFrame = frame
		lines := m.sakuraTree()
		if len(lines) != sakuraTreeRows {
			t.Fatalf("frame %d has %d rows, want %d", frame, len(lines), sakuraTreeRows)
		}
		for _, line := range lines {
			if got := lipgloss.Width(line); got != sakuraTreeWidth {
				t.Fatalf("frame %d row is %d cells wide, want %d", frame, got, sakuraTreeWidth)
			}
		}
	}
}

// The wind never dies: however long the start screen sits there, petals are
// still being shaken loose, drifting and landing inside the scene.
func TestPetalsKeepBlowing(t *testing.T) {
	for _, frame := range []int{0, 1, 50, 173, 500, 5000, 100000} {
		petals := petalsAt(frame)
		airborne := 0
		for _, petal := range petals {
			if petal.column < 0 || petal.column >= sakuraTreeWidth || petal.row < 0 || petal.row >= sakuraTreeRows {
				t.Fatalf("frame %d petal at (%d,%d) outside the scene", frame, petal.column, petal.row)
			}
			if !petal.resting {
				airborne++
			}
		}
		if airborne == 0 {
			t.Fatalf("frame %d has no petals in the air", frame)
		}
		if len(petals) > 40 {
			t.Fatalf("frame %d has %d petals, want a light drift", frame, len(petals))
		}
	}
}

// A gust both releases more petals and carries them further sideways than a
// calm of the same length.
func TestWindGustsReleaseAndPushHarder(t *testing.T) {
	const window = 50.0
	calm, gust := 1e9, 0.0
	for start := 0.0; start < 1000; start++ {
		blown := windIntegral(start+window) - windIntegral(start)
		calm = min(calm, blown)
		gust = max(gust, blown)
	}
	if gust < 1.8*calm {
		t.Fatalf("gust integral %.1f is not much stronger than calm %.1f", gust, calm)
	}
	if released := gust / petalSpawnSpacing; released <= calm/petalSpawnSpacing {
		t.Fatalf("gust releases %.1f petals, calm %.1f", released, calm/petalSpawnSpacing)
	}
	for frame := 0.0; frame < 2000; frame++ {
		if windAt(frame) <= 0 {
			t.Fatalf("wind died at frame %.0f", frame)
		}
	}
}

func TestHandlePetalsStopsAndResumes(t *testing.T) {
	m := newModel(t.Context(), Options{})
	m.terminalFocused = true
	m.reducedMotion = false

	next, cmd := m.handlePetals(petalMsg{seq: m.petalSeq})
	m = next.(model)
	if cmd == nil || m.petalFrame != 1 {
		t.Fatalf("focused start screen: cmd %v frame %d, want ticking", cmd, m.petalFrame)
	}

	// Blur stops the loop; refocusing restarts it, and a tick from the old
	// loop cannot resurrect a second one.
	m.terminalFocused = false
	if _, cmd := m.handlePetals(petalMsg{seq: m.petalSeq}); cmd != nil {
		t.Fatal("blurred start screen kept ticking")
	}
	if _, cmd := m.startPetals(); cmd != nil {
		t.Fatal("startPetals ticked while blurred")
	}
	m.terminalFocused = true
	stale := m.petalSeq
	m, cmd = m.startPetals()
	if cmd == nil {
		t.Fatal("refocus did not restart the wind")
	}
	if next, cmd := m.handlePetals(petalMsg{seq: stale}); cmd != nil || next.(model).petalFrame != m.petalFrame {
		t.Fatal("stale tick advanced the scene")
	}

	// Once the conversation starts, the wind stops for good.
	m.transcript = append(m.transcript, transcriptRow{kind: rowUser, text: "oi"})
	if _, cmd := m.handlePetals(petalMsg{seq: m.petalSeq}); cmd != nil {
		t.Fatal("petals kept ticking after the conversation started")
	}
	if _, cmd := m.startPetals(); cmd != nil {
		t.Fatal("startPetals ticked over a started conversation")
	}
}

func TestReducedMotionFreezesTheScene(t *testing.T) {
	m := newModel(t.Context(), Options{})
	m.reducedMotion = true
	if _, cmd := m.startPetals(); cmd != nil {
		t.Fatal("reduced motion started the wind")
	}
	m.petalFrame = 0
	still := strings.Join(m.sakuraTree(), "\n")
	m.petalFrame = 500
	if got := strings.Join(m.sakuraTree(), "\n"); got != still {
		t.Fatal("reduced motion scene moved")
	}
}

func TestStartScreenDropsTheTreeWhenItDoesNotFit(t *testing.T) {
	m := newModel(t.Context(), Options{})
	m.noColor = false
	m.width, m.height = 100, 30
	assertContains(t, plainRender(t, m.emptyState(100)), "▀")
	assertNotContains(t, plainRender(t, m.emptyState(50)), "▀")
	m.height = 16
	small := plainRender(t, m.emptyState(100))
	assertNotContains(t, small, "▀")
	assertContains(t, small, "✿ sakura")
}
