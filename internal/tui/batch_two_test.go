package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"sakura/internal/agent"
)

func TestComposerModelUsesPaddingBeforeTruncating(t *testing.T) {
	m := mouseTestModel()
	m.modelName = "muse-ember-1.1"
	for _, width := range []int{40, 57, 58, 79, 80, 99, 100, 120} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m.width = width
			box := plainRender(t, m.composerBox(width))
			lines := strings.Split(box, "\n")
			top := lines[0]
			assertContains(t, top, m.modelName)
			assertNotContains(t, top, "…")
			assertRenderedLineWidths(t, box, width)
		})
	}
}

func TestWorkspaceIsInTheStatusAndOnlyTheCard(t *testing.T) {
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, t.TempDir())
	}
	m := newModel(context.Background(), Options{Cwd: "/workspace/sakura", Version: "1.2.3"})
	for _, mode := range []agent.PermissionMode{agent.PermissionModeAsk, agent.PermissionModeAuto} {
		m.permissionMode = mode
		for _, width := range []int{40, 57, 58, 79, 80, 99, 100, 120} {
			assertNotContains(t, plainRender(t, m.emptyState(width)), "/workspace/sakura")
			status := plainRender(t, m.statusLine(width))
			label, _ := m.modeLabel()
			assertContains(t, status, label)
			if width >= 57 {
				assertContains(t, status, "/workspace/sakura")
			}
			if got := lipgloss.Width(status); got > width {
				t.Fatalf("status width = %d, want <= %d: %q", got, width, status)
			}
		}
	}
	assertContains(t, plainRender(t, m.emptyState(120)), "v1.2.3")
	m.cwd = "/workspace/" + strings.Repeat("界", 100)
	if got := lipgloss.Width(m.statusLine(40)); got > 40 {
		t.Fatalf("long workspace status width = %d, want <= 40", got)
	}
	m.exitConfirmActive = true
	status := plainRender(t, m.statusLine(40))
	assertContains(t, status, ctrlCExitConfirmText)
	assertNotContains(t, status, "/workspace")
}

func TestStatusWorkspaceKeepsLastFolders(t *testing.T) {
	m := model{permissionMode: agent.PermissionModeAsk, cwd: "/srv/code/team/sakura"}
	status := plainRender(t, m.statusLine(80))
	assertContains(t, status, "team/sakura")
	assertNotContains(t, status, "code")
}
