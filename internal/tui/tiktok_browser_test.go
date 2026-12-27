package tui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

type fakeTikTokBrowser struct {
	playing []bool
	nexts   int
	prevs   int
	closed  bool
	frame   []byte
	status  tiktokBrowserStatus
	snapErr error
}

func (f *fakeTikTokBrowser) snapshot(cols, rows int) ([]byte, tiktokBrowserStatus, error) {
	if f.snapErr != nil {
		return nil, tiktokBrowserDead, f.snapErr
	}
	if f.frame == nil {
		return nil, f.status, nil
	}
	// Echo a frame at whatever size was asked for, like the real
	// session converting the latest screencast image.
	frame := make([]byte, cols*rows*3)
	copy(frame, f.frame)
	return frame, f.status, nil
}

func (f *fakeTikTokBrowser) setPlaying(playing bool) {
	f.playing = append(f.playing, playing)
}
func (f *fakeTikTokBrowser) next() { f.nexts++ }
func (f *fakeTikTokBrowser) prev() { f.prevs++ }
func (f *fakeTikTokBrowser) close() {
	f.closed = true
}

// stubTikTokBrowserEnv wires chrome discovery + session startup to
// fakes and returns the session the next start will hand out.
func stubTikTokBrowserEnv(t *testing.T, dir string, chrome string, session *fakeTikTokBrowser, startErr error) {
	t.Helper()
	oldFind, oldStart, oldLogin := tiktokFindChrome, tiktokStartBrowserSession, tiktokStartLogin
	tiktokFindChrome = func() string { return chrome }
	tiktokStartBrowserSession = func(ctx context.Context, chromePath, profileDir string) (tiktokBrowserSession, error) {
		if startErr != nil {
			return nil, startErr
		}
		return session, nil
	}
	t.Cleanup(func() {
		tiktokFindChrome, tiktokStartBrowserSession, tiktokStartLogin = oldFind, oldStart, oldLogin
	})
}

func writeTikTokSession(t *testing.T, dir string) {
	t.Helper()
	cookies := filepath.Join(tiktokBrowserProfileDir(dir), "Default", "Network", "Cookies")
	if err := os.MkdirAll(filepath.Dir(cookies), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cookies, []byte("session"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTikTokBrowserProfileAndArgs(t *testing.T) {
	dir := t.TempDir()
	if tiktokBrowserHasSession(tiktokBrowserProfileDir(dir)) {
		t.Fatal("empty profile should not look signed in")
	}
	writeTikTokSession(t, dir)
	if !tiktokBrowserHasSession(tiktokBrowserProfileDir(dir)) {
		t.Fatal("cookies store should look signed in")
	}

	profile := tiktokBrowserProfileDir(dir)
	args := strings.Join(tiktokBrowserArgs(profile), " ")
	for _, want := range []string{
		"--user-data-dir=" + profile,
		"--headless=new",
		"--remote-debugging-address=127.0.0.1",
		"--remote-debugging-port=0",
		tiktokForYouURL,
	} {
		if !strings.Contains(args, want) {
			t.Fatalf("browser args missing %q: %s", want, args)
		}
	}
	loginArgs := strings.Join(tiktokLoginArgs(profile), " ")
	if strings.Contains(loginArgs, "remote-debugging") || strings.Contains(loginArgs, "headless") {
		t.Fatalf("login window must be visible and undriven: %s", loginArgs)
	}
	if !strings.Contains(loginArgs, tiktokLoginURL) {
		t.Fatalf("login args missing login URL: %s", loginArgs)
	}
}

func TestTikTokPlainCommandPrefersSignedInBrowser(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	session := &fakeTikTokBrowser{}
	stubTikTokBrowserEnv(t, dir, "/fake/chrome", session, nil)
	writeTikTokSession(t, dir)
	writeTikTokFiles(t, dir, "fallback.mp4")

	m := model{cwd: dir, width: 100, height: 40}
	next, cmd := m.handleTikTokCommand("")
	m = next.(model)
	if !m.tiktokState.enabled || !m.tiktokState.sourceBrowser {
		t.Fatalf("plain /tiktok should pick the signed-in browser: %+v", m.tiktokState)
	}
	if len(m.tiktokState.playlist) != 1 {
		t.Fatalf("playlist should be scanned as fallback: %v", m.tiktokState.playlist)
	}
	if cmd == nil {
		t.Fatal("browser startup command expected")
	}
	// Deliver the async startup result like the update loop would.
	msg := cmd()
	started, ok := msg.(tiktokBrowserStartedMsg)
	if !ok {
		t.Fatalf("startup msg = %T", msg)
	}
	m, _ = m.handleTikTokBrowserStarted(started)
	if m.tiktokState.browser == nil {
		t.Fatal("session not installed after startup")
	}

	// Busy: playing. Prompt: paused in the page + panel hidden.
	m.pending = true
	m, _ = m.syncTikTok()
	if got := session.playing[len(session.playing)-1]; !got {
		t.Fatal("busy should setPlaying(true)")
	}
	if m.tiktokPanelView(100) == "" {
		t.Fatal("panel should show while busy")
	}
	m.pendingPermission = &pendingPermissionPrompt{}
	m, _ = m.syncTikTok()
	if got := session.playing[len(session.playing)-1]; got {
		t.Fatal("prompt should pause the video in the page")
	}
	if m.tiktokPanelView(100) != "" {
		t.Fatal("panel must hide while the user is being asked")
	}

	// Answered: resumes. Idle: pauses again.
	m.pendingPermission = nil
	m, _ = m.syncTikTok()
	if got := session.playing[len(session.playing)-1]; !got {
		t.Fatal("answering should resume playback")
	}
	m.pending = false
	m, _ = m.syncTikTok()
	if got := session.playing[len(session.playing)-1]; got {
		t.Fatal("idle should pause the video in the page")
	}

	// Toggle off closes the browser session.
	next, _ = m.handleTikTokCommand("")
	m = next.(model)
	if m.tiktokState.enabled || !session.closed {
		t.Fatal("toggling off should close the browser session")
	}
}

func TestTikTokBrowserKeysAndStatusNotices(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	session := &fakeTikTokBrowser{frame: []byte{255, 0, 0}}
	stubTikTokBrowserEnv(t, dir, "/fake/chrome", session, nil)

	m := model{cwd: dir, width: 100, height: 40, pending: true}
	next, cmd := m.handleTikTokCommand("browser")
	m = next.(model)
	m, _ = m.handleTikTokBrowserStarted(cmd().(tiktokBrowserStartedMsg))
	m, _ = m.syncTikTok()

	// Tick pulls a frame into the panel.
	m.tiktokState.ticking = true
	m, _ = m.handleTikTokTick(tiktokTickMsg{seq: m.tiktokState.tickSeq})
	if m.tiktokState.lastFrame == nil {
		t.Fatal("tick should install the screencast frame")
	}
	if view := m.tiktokPanelView(100); !strings.Contains(view, "▀") {
		t.Fatalf("panel should render the frame:\n%s", view)
	}

	// n/p/space go to the page.
	next2, _, handled := m.handleTikTokKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if !handled || session.nexts != 1 {
		t.Fatal("n should advance the feed")
	}
	m = next2
	next2, _, handled = m.handleTikTokKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
	if !handled || session.prevs != 1 {
		t.Fatal("p should go back in the feed")
	}
	m = next2
	next2, _, handled = m.handleTikTokKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if !handled || !next2.tiktokState.manualPaused {
		t.Fatal("space should manual-pause")
	}
	if got := session.playing[len(session.playing)-1]; got {
		t.Fatal("manual pause should pause the page video")
	}
	m = next2
	m.tiktokState.manualPaused = false

	// Login wall is announced once, not every tick.
	session.status = tiktokBrowserLoginWall
	before := len(m.transcript)
	m, _ = m.handleTikTokBrowserTick()
	m, _ = m.handleTikTokBrowserTick()
	if len(m.transcript) != before+1 {
		t.Fatalf("login wall should notify once, transcript grew by %d", len(m.transcript)-before)
	}
	if !strings.Contains(m.transcript[len(m.transcript)-1].text, "/tiktok login") {
		t.Fatalf("login wall notice should suggest login: %q", m.transcript[len(m.transcript)-1].text)
	}
}

func TestTikTokBrowserFailureFallsBackToPlaylist(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	session := &fakeTikTokBrowser{}
	stubTikTokBrowserEnv(t, dir, "/fake/chrome", session, errors.New("chrome exited"))
	writeTikTokSession(t, dir)
	writeTikTokFiles(t, dir, "one.mp4")

	m := model{cwd: dir, width: 100, height: 40}
	next, cmd := m.handleTikTokCommand("")
	m = next.(model)
	m, _ = m.handleTikTokBrowserStarted(cmd().(tiktokBrowserStartedMsg))
	if !m.tiktokState.enabled || m.tiktokState.sourceBrowser {
		t.Fatalf("should fall back to playlist: %+v", m.tiktokState)
	}
	if len(m.tiktokState.playlist) != 1 {
		t.Fatalf("fallback playlist = %v", m.tiktokState.playlist)
	}

	// No playlist to fall back to: mode turns off with a notice.
	dir2 := t.TempDir()
	stubTikTokEnv(t, dir2, map[string]bool{"ffmpeg": true})
	stubTikTokBrowserEnv(t, dir2, "/fake/chrome", session, errors.New("chrome exited"))
	writeTikTokSession(t, dir2)
	m = model{cwd: dir2, width: 100, height: 40}
	next, cmd = m.handleTikTokCommand("")
	m = next.(model)
	m, _ = m.handleTikTokBrowserStarted(cmd().(tiktokBrowserStartedMsg))
	if m.tiktokState.enabled {
		t.Fatal("mode should disable when browser fails with no fallback")
	}
}

func TestTikTokBrowserNoChromeAndLogin(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	session := &fakeTikTokBrowser{}
	stubTikTokBrowserEnv(t, dir, "", session, nil)

	// Forced browser without Chrome falls back to the playlist.
	writeTikTokFiles(t, dir, "one.mp4")
	m := model{cwd: dir, width: 100, height: 40}
	next, _ := m.handleTikTokCommand("browser")
	m = next.(model)
	if !m.tiktokState.enabled || m.tiktokState.sourceBrowser {
		t.Fatalf("no chrome should fall back to playlist: %+v", m.tiktokState)
	}

	// Login without Chrome explains instead of launching anything.
	next, _ = m.handleTikTokCommand("login")
	m = next.(model)
	if !strings.Contains(m.transcript[len(m.transcript)-1].text, "Chrome") {
		t.Fatalf("login without chrome should explain: %q", m.transcript[len(m.transcript)-1].text)
	}

	// Login with Chrome launches the visible window once.
	stubTikTokBrowserEnv(t, dir, "/fake/chrome", session, nil)
	launches := 0
	tiktokStartLogin = func(chromePath, profileDir string) (*exec.Cmd, error) {
		launches++
		if profileDir != tiktokBrowserProfileDir(dir) {
			t.Fatalf("login profile = %s", profileDir)
		}
		cmd := exec.Command("sleep", "30")
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return cmd, nil
	}
	next, _ = m.handleTikTokCommand("login")
	m = next.(model)
	if launches != 1 || !m.tiktokLoginRunning() {
		t.Fatal("login should launch the visible window")
	}
	// Browser mode refuses while the login window holds the profile.
	next, _ = m.handleTikTokCommand("browser")
	m = next.(model)
	if m.tiktokState.sourceBrowser {
		t.Fatal("browser mode must wait for the login window to close")
	}
	// Shutdown kills the login window too.
	m.shutdownTikTok()
	if m.tiktokLoginRunning() {
		// Wait briefly for the reaper goroutine.
		for i := 0; i < 100 && m.tiktokLoginRunning(); i++ {
			exec.Command("sleep", "0.01").Run()
		}
	}
	if m.tiktokLoginRunning() {
		t.Fatal("shutdown should kill the login window")
	}
}

func TestTikTokPlainCommandOpensLoginWhenNothingToPlay(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, nil) // no ffmpeg either: the browser does not need it
	stubTikTokBrowserEnv(t, dir, "/fake/chrome", &fakeTikTokBrowser{}, nil)
	launches := 0
	tiktokStartLogin = func(string, string) (*exec.Cmd, error) {
		launches++
		return nil, errors.New("fake launch")
	}

	m := model{cwd: dir, width: 100, height: 40}
	next, _ := m.handleTikTokCommand("local")
	m = next.(model)
	if launches != 0 {
		t.Fatal("/tiktok local must never open the login window")
	}
	next, _ = m.handleTikTokCommand("")
	m = next.(model)
	if launches != 1 {
		t.Fatalf("login launches = %d, want 1: %q", launches, lastTranscriptText(m))
	}

	writeTikTokFiles(t, dir, "one.mp4")
	_, _ = m.handleTikTokCommand("")
	if launches != 1 {
		t.Fatal("a playlist with videos must play instead of asking for login")
	}
}

func TestTikTokBrowserStartedAfterDisableClosesSession(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	session := &fakeTikTokBrowser{}
	stubTikTokBrowserEnv(t, dir, "/fake/chrome", session, nil)

	m := model{cwd: dir, width: 100, height: 40}
	next, cmd := m.handleTikTokCommand("browser")
	m = next.(model)
	next, _ = m.handleTikTokCommand("off")
	m = next.(model)
	m, _ = m.handleTikTokBrowserStarted(cmd().(tiktokBrowserStartedMsg))
	if !session.closed {
		t.Fatal("session started after disable must be closed, not leaked")
	}
	if m.tiktokState.browser != nil {
		t.Fatal("disabled mode must not keep a browser session")
	}
}
