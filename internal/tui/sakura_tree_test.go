package tui

import (
	"testing"

	"charm.land/lipgloss/v2"
)

func TestSakuraTreeKeepsItsSizeAndPetalsSettle(t *testing.T) {
	m := newModel(t.Context(), Options{})
	m.terminalFocused = true
	m.petalFrame = 0
	for ticks := 0; ; ticks++ {
		lines := m.sakuraTree()
		if len(lines) != sakuraTreeRows {
			t.Fatalf("frame %d has %d rows, want %d", m.petalFrame, len(lines), sakuraTreeRows)
		}
		for _, line := range lines {
			if got := lipgloss.Width(line); got != sakuraTreeWidth {
				t.Fatalf("frame %d row is %d cells wide, want %d", m.petalFrame, got, sakuraTreeWidth)
			}
		}
		next, cmd := m.Update(petalMsg{})
		m = next.(model)
		if cmd == nil {
			break
		}
		if ticks > petalLastFrame {
			t.Fatal("petals never stop falling")
		}
	}
	for index := range petalCount {
		if _, row, ok := petalAt(index, petalLastFrame); !ok || row != sakuraTreeRows-1 {
			t.Fatalf("petal %d rests on row %d (visible %v), want the ground", index, row, ok)
		}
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
