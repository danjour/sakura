package tui

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"sakura/internal/peermsg"
)

func TestWindowTitleIdleAndContext(t *testing.T) {
	t.Setenv("TEA_TRACE", "")
	t.Run("workspace only", func(t *testing.T) {
		m := newModel(context.Background(), Options{Cwd: "/workspace/meu-projeto"})
		if got, want := m.View().WindowTitle, "✿ sakura · meu-projeto"; got != want {
			t.Fatalf("WindowTitle = %q, want %q", got, want)
		}
	})

	t.Run("trailing slash cleaned", func(t *testing.T) {
		m := newModel(context.Background(), Options{Cwd: "/workspace/meu-projeto/"})
		if got, want := m.View().WindowTitle, "✿ sakura · meu-projeto"; got != want {
			t.Fatalf("WindowTitle = %q, want %q", got, want)
		}
	})

	t.Run("session title precedes workspace", func(t *testing.T) {
		m := newModel(context.Background(), Options{Cwd: "/workspace/meu-projeto"})
		m.activeSession.Title = "Ajustar autenticacao"
		if got, want := m.View().WindowTitle, "✿ sakura · Ajustar autenticacao · meu-projeto"; got != want {
			t.Fatalf("WindowTitle = %q, want %q", got, want)
		}
	})

	t.Run("pending session title used before active title exists", func(t *testing.T) {
		m := newModel(context.Background(), Options{Cwd: "/workspace/meu-projeto"})
		m.pendingSessionTitle = "Nova sessao"
		if got, want := m.View().WindowTitle, "✿ sakura · Nova sessao · meu-projeto"; got != want {
			t.Fatalf("WindowTitle = %q, want %q", got, want)
		}
	})

	t.Run("deduplicates identical session and workspace names", func(t *testing.T) {
		m := newModel(context.Background(), Options{Cwd: "/workspace/Meu-Projeto"})
		m.activeSession.Title = "meu-projeto"
		if got, want := m.View().WindowTitle, "✿ sakura · meu-projeto"; got != want {
			t.Fatalf("WindowTitle = %q, want %q", got, want)
		}
	})

	t.Run("root or empty cwd falls back to brand only", func(t *testing.T) {
		roots := []string{"", ".", "/"}
		if runtime.GOOS == "windows" {
			roots = append(roots, `C:\`, `\`)
		}
		for _, cwd := range roots {
			m := model{cwd: cwd}
			if got, want := m.windowTitle(), "✿ sakura"; got != want {
				t.Fatalf("cwd=%q: windowTitle = %q, want %q", cwd, got, want)
			}
		}
	})

	t.Run("native joined path extracts basename", func(t *testing.T) {
		cwd := filepath.Join(t.TempDir(), "my-app")
		m := newModel(context.Background(), Options{Cwd: cwd})
		if got, want := m.View().WindowTitle, "✿ sakura · my-app"; got != want {
			t.Fatalf("WindowTitle = %q, want %q", got, want)
		}
	})
}

func TestWindowTitleOmitsContextDuringTrace(t *testing.T) {
	t.Setenv("TEA_TRACE", filepath.Join(t.TempDir(), "tea.log"))
	m := newModel(context.Background(), Options{Cwd: "/workspace/privado"})
	m.pendingSessionTitle = "primeira mensagem"
	if got := m.View().WindowTitle; got != "✿ sakura" {
		t.Fatalf("pending session during trace: %q", got)
	}
	m.activeSession.Title = "sessão privada"
	m.pending = true
	m.reducedMotion = true
	if got := m.View().WindowTitle; got != "● sakura" {
		t.Fatalf("active session during trace: %q", got)
	}
}

func TestWindowTitleActivityStates(t *testing.T) {
	t.Setenv("TEA_TRACE", "")
	t.Run("busy animates on stride and holds steady mid-stride", func(t *testing.T) {
		m := model{cwd: "/workspace/sakura", pending: true, spinnerPhase: 0}
		frame0 := m.windowTitle()
		if !strings.HasPrefix(frame0, windowTitleBusyGlyphs[0]+" sakura") {
			t.Fatalf("frame0 = %q, want prefix %q", frame0, windowTitleBusyGlyphs[0]+" sakura")
		}

		m.spinnerPhase = windowTitleSpinnerStride - 1
		if got := m.windowTitle(); got != frame0 {
			t.Fatalf("mid-stride frame = %q, want %q", got, frame0)
		}

		m.spinnerPhase = windowTitleSpinnerStride
		frame1 := m.windowTitle()
		if !strings.HasPrefix(frame1, windowTitleBusyGlyphs[1]+" sakura") {
			t.Fatalf("frame1 = %q, want prefix %q", frame1, windowTitleBusyGlyphs[1]+" sakura")
		}
	})

	t.Run("compact and doctor in flight show busy indicator", func(t *testing.T) {
		compact := model{cwd: "/workspace/sakura", compactInFlight: true}
		if !strings.HasPrefix(compact.windowTitle(), windowTitleBusyGlyphs[0]+" sakura") {
			t.Fatalf("compact title = %q", compact.windowTitle())
		}
		doctor := model{cwd: "/workspace/sakura", doctorInFlight: true}
		if !strings.HasPrefix(doctor.windowTitle(), windowTitleBusyGlyphs[0]+" sakura") {
			t.Fatalf("doctor title = %q", doctor.windowTitle())
		}
	})

	t.Run("reduced motion uses static busy glyph", func(t *testing.T) {
		m := model{cwd: "/workspace/sakura", pending: true, reducedMotion: true, spinnerPhase: 99}
		if got, want := m.windowTitle(), windowTitleReducedBusy+" sakura · sakura"; got != want {
			t.Fatalf("reduced motion title = %q, want %q", got, want)
		}
	})

	t.Run("waiting for user input overrides busy spinner", func(t *testing.T) {
		cases := []struct {
			name string
			m    model
		}{
			{"permission", model{cwd: "/workspace/app", pending: true, pendingPermission: &pendingPermissionPrompt{}}},
			{"ask_user", model{cwd: "/workspace/app", pending: true, pendingAskUser: &pendingAskUserPrompt{}}},
			{"spec_review", model{cwd: "/workspace/app", pending: true, pendingSpecReview: &pendingSpecReviewPrompt{}}},
			{"peer_approval", model{cwd: "/workspace/app", pending: true, peerPendingApproval: &peermsg.InboundMessage{ID: "p1"}}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if got, want := tc.m.windowTitle(), "◈ sakura · app"; got != want {
					t.Fatalf("%s windowTitle = %q, want %q", tc.name, got, want)
				}
			})
		}
	})
}

func TestWindowTitleSanitizesEscapesAndControls(t *testing.T) {
	t.Setenv("TEA_TRACE", "")
	m := model{
		cwd: "/workspace/proj\x1b]2;evil\x07name",
	}
	m.activeSession.Title = "\x1b[31mFix\x1b[0m\n\tauth\x07\x7f\u009c\x1b]0;spoof\x1b\\ flow"

	got := m.windowTitle()
	if got != "✿ sakura · Fix auth flow · projname" {
		t.Fatalf("sanitized windowTitle = %q", got)
	}
	for _, r := range got {
		if unicode.IsControl(r) {
			t.Fatalf("control rune %U leaked into WindowTitle %q", r, got)
		}
	}
}

func TestSanitizeWindowTitleText(t *testing.T) {
	for _, tc := range []struct{ name, control string }{
		{"bidi", "\u202e\u202c\u2066\u2069"},
		{"zero width", "\u200b\u200c\u200d\ufeff"},
		{"CSI", "\x1b[31m"},
		{"OSC", "\x1b]2;spoof\a"},
		{"DCS", "\x1bP1;2qhidden\amore\x1b\\"},
		{"SOS", "\x1bXhidden\x1b\\"},
		{"PM", "\x1b^hidden\x1b\\"},
		{"APC", "\x1b_hidden\x1b\\"},
		{"C1", "\u0090hidden\u009c\u0098hidden\u009c\u009b31m\u009d2;spoof\u009c"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanitizeWindowTitleText("ação" + tc.control + " útil"); got != "ação útil" {
				t.Fatalf("sanitized title = %q", got)
			}
		})
	}
}

func TestWindowTitleTruncatesCleanly(t *testing.T) {
	t.Setenv("TEA_TRACE", "")
	m := model{cwd: "/workspace/meu-projeto"}
	m.activeSession.Title = strings.Repeat("palavra ", 20)

	got := m.windowTitle()
	if n := utf8.RuneCountInString(got); n > windowTitleMaxRunes {
		t.Fatalf("windowTitle has %d runes, want <= %d: %q", n, windowTitleMaxRunes, got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated windowTitle must end with ellipsis: %q", got)
	}
	if strings.HasSuffix(got, " …") || strings.HasSuffix(got, "·…") {
		t.Fatalf("truncated windowTitle left dangling separator: %q", got)
	}
}

func TestWindowTitleEmitsAndClearsOSC2InProgram(t *testing.T) {
	t.Setenv("TEA_TRACE", "")
	m := newModel(context.Background(), Options{Cwd: "/workspace/meu-projeto", AltScreen: true})
	m.gitBranch = "main"
	terminal := &syncTerminal{}
	p := tea.NewProgram(m, tea.WithInput(nil), tea.WithOutput(terminal), tea.WithWindowSize(100, 30))

	done := make(chan error, 1)
	go func() {
		_, err := p.Run()
		done <- err
	}()
	t.Cleanup(p.Kill)

	wantSet := "\x1b]2;✿ sakura · meu-projeto"
	waitUntil(t, "OSC 2 window title emission", func() bool {
		return strings.Contains(terminal.snapshot(), wantSet)
	})

	p.Send(tea.QuitMsg{})
	if err := <-done; err != nil {
		t.Fatalf("program run: %v", err)
	}

	out := terminal.snapshot()
	setIdx := strings.Index(out, wantSet)
	if setIdx < 0 {
		t.Fatalf("terminal output missing OSC 2 set sequence %q", wantSet)
	}
	tail := out[setIdx+len(wantSet):]
	if !strings.Contains(tail, "\x1b]2;\x07") && !strings.Contains(tail, "\x1b]2;\x1b\\") {
		t.Fatalf("terminal output did not clear OSC 2 window title on exit: %q", tail)
	}
}
