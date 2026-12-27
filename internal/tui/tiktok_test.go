package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"sakura/internal/media"
)

func stubTikTokEnv(t *testing.T, dir string, tools map[string]bool) {
	t.Helper()
	oldLookPath, oldDir, oldStart := tiktokLookPath, tiktokDefaultDir, tiktokStartPlayer
	oldFindChrome := tiktokFindChrome
	tiktokLookPath = func(name string) (string, error) {
		if tools[name] {
			return "/fake/" + name, nil
		}
		return "", exec.ErrNotFound
	}
	tiktokDefaultDir = func() (string, error) { return dir, nil }
	// No browser by default: playlist tests must not depend on a
	// real Chrome being installed on the test machine.
	tiktokFindChrome = func() string { return "" }
	t.Cleanup(func() {
		tiktokLookPath, tiktokDefaultDir, tiktokStartPlayer = oldLookPath, oldDir, oldStart
		tiktokFindChrome = oldFindChrome
	})
}

func writeTikTokFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fake"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTikTokCommandParsingAndHelp(t *testing.T) {
	parsed := parseCommand("/tiktok https://www.tiktok.com/@x/video/1")
	if parsed.kind != commandTikTok || parsed.name != "/tiktok" {
		t.Fatalf("parse = %+v", parsed)
	}
	if !strings.Contains(parsed.text, "tiktok.com") {
		t.Fatalf("args lost: %q", parsed.text)
	}
	if help := formatGroupedCommandHelp(); !strings.Contains(help, "/tiktok") {
		t.Fatalf("help missing /tiktok:\n%s", help)
	}
}

func TestTikTokPlaylistScanAndResolve(t *testing.T) {
	dir := t.TempDir()
	writeTikTokFiles(t, dir, "b.mp4", "a.webm", "notes.txt", "cache/c.mov", "cache/skip.part")

	got := scanTikTokPlaylist(dir)
	want := []string{
		filepath.Join(dir, "a.webm"),
		filepath.Join(dir, "b.mp4"),
		filepath.Join(dir, "cache", "c.mov"),
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("scan = %v, want %v", got, want)
	}

	if files := resolveTikTokPath("b.mp4", dir); len(files) != 1 {
		t.Fatalf("resolve file = %v", files)
	}
	if files := resolveTikTokPath(".", dir); len(files) != 3 {
		t.Fatalf("resolve dir = %v", files)
	}
	if files := resolveTikTokPath("missing.mp4", dir); files != nil {
		t.Fatalf("resolve missing = %v", files)
	}
	if files := resolveTikTokPath("notes.txt", dir); files != nil {
		t.Fatalf("resolve non-video = %v", files)
	}
}

func TestTikTokToggleOnOffAndEmpty(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})

	m := model{cwd: dir, width: 100, height: 40}
	next, _ := m.handleTikTokCommand("")
	m = next.(model)
	if m.tiktokState != nil && m.tiktokState.enabled {
		t.Fatal("enabled with empty playlist")
	}
	if !strings.Contains(m.transcript[len(m.transcript)-1].text, dir) {
		t.Fatalf("empty notice should name the folder: %q", m.transcript[len(m.transcript)-1].text)
	}

	writeTikTokFiles(t, dir, "one.mp4", "two.mp4")
	next, _ = m.handleTikTokCommand("")
	m = next.(model)
	if !m.tiktokState.enabled || len(m.tiktokState.playlist) != 2 {
		t.Fatalf("state after enable: %+v", m.tiktokState)
	}
	next, _ = m.handleTikTokCommand("")
	m = next.(model)
	if m.tiktokState.enabled {
		t.Fatal("second /tiktok should toggle off")
	}
}

func TestTikTokUsesManagedFFmpegWhenNotOnPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	configHome := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "APPDATA"} {
		t.Setenv(key, configHome)
	}
	dir := t.TempDir()
	lookPath := tiktokLookPath
	stubTikTokEnv(t, dir, nil)
	tiktokLookPath = lookPath // the real lookup is what is under test
	writeTikTokFiles(t, dir, "one.mp4")

	next, _ := model{cwd: dir}.handleTikTokCommand("")
	m := next.(model)
	if m.tiktokState.enabled {
		t.Fatal("enabled without any ffmpeg")
	}
	if notice, hint := lastTranscriptText(m), media.FFmpegMissingHint(runtime.GOOS, runtime.GOARCH); !strings.Contains(notice, hint) {
		t.Fatalf("notice = %q, want install hint %q", notice, hint)
	}

	root, err := media.DefaultFFmpegRoot()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(root, configHome) {
		t.Fatalf("ffmpeg root %q escapes the test config home", root)
	}
	ffmpegPath, ffprobePath := media.FFmpegManagedPaths(root, runtime.GOOS, runtime.GOARCH)
	if err := os.MkdirAll(filepath.Dir(ffmpegPath), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		ffmpegPath:  "fake",
		ffprobePath: "fake",
		filepath.Join(filepath.Dir(ffmpegPath), ".sakura-installed"): media.FFmpegVersion,
	} {
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	next, _ = m.handleTikTokCommand("")
	m = next.(model)
	if !m.tiktokState.enabled {
		t.Fatalf("managed ffmpeg ignored: %q", lastTranscriptText(m))
	}
	if got, err := tiktokLookPath("ffmpeg"); err != nil || got != ffmpegPath {
		t.Fatalf("player ffmpeg = %q, %v; want %q", got, err, ffmpegPath)
	}
}

func TestTikTokURLWithoutYtDlpAndDownloadArgs(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})

	m := model{cwd: dir}
	next, cmd := m.handleTikTokCommand("https://www.tiktok.com/@x/video/1")
	m = next.(model)
	if cmd != nil {
		t.Fatal("download started without yt-dlp")
	}
	if m.tiktokState.enabled {
		t.Fatal("enabled with no source")
	}

	args := tiktokDownloadArgs("https://www.tiktok.com/@x/video/1", "/cache")
	if args[len(args)-2] != "--" || !strings.Contains(args[len(args)-1], "tiktok.com") {
		t.Fatalf("url must be last after --: %v", args)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--no-playlist") || strings.Contains(joined, "cookies") {
		t.Fatalf("unexpected yt-dlp args: %v", args)
	}
}

func TestTikTokDownloadedAppendsToPlaylist(t *testing.T) {
	m := model{}
	m.tiktok().enabled = true
	m, _ = m.handleTikTokDownload(tiktokDownloadMsg{url: "u", path: "/cache/1.mp4"})
	if len(m.tiktokState.playlist) != 1 {
		t.Fatalf("playlist = %v", m.tiktokState.playlist)
	}
	m, _ = m.handleTikTokDownload(tiktokDownloadMsg{url: "u", path: "/cache/1.mp4"})
	if len(m.tiktokState.playlist) != 1 {
		t.Fatalf("duplicate appended: %v", m.tiktokState.playlist)
	}
}

// fakeTikTokPlayer installs a player stub recording start offsets.
func fakeTikTokPlayer(t *testing.T) *[]float64 {
	t.Helper()
	var offsets []float64
	tiktokStartPlayer = func(_, _ string, offset float64, width, height int) (*tiktokPlayer, error) {
		offsets = append(offsets, offset)
		return &tiktokPlayer{width: width, height: height, startOffset: offset}, nil
	}
	return &offsets
}

func busyTikTokModel() model {
	m := model{width: 100, height: 40, pending: true}
	st := m.tiktok()
	st.enabled = true
	st.playlist = []string{"/v/a.mp4", "/v/b.mp4"}
	return m
}

func TestTikTokSyncBusyPromptIdleTransitions(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	offsets := fakeTikTokPlayer(t)

	m := busyTikTokModel()
	m, cmd := m.syncTikTok()
	if m.tiktokState.player == nil || cmd == nil {
		t.Fatal("busy + enabled should start playing with a tick")
	}
	if !m.tiktokVisible() || m.tiktokPanelView(100) == "" {
		t.Fatal("panel should be visible while busy")
	}

	// Agent asks something: pause, hide, keep the offset.
	m.tiktokState.player.framesRead = 24 // 2s at 12fps
	m.pendingPermission = &pendingPermissionPrompt{}
	m, _ = m.syncTikTok()
	if m.tiktokState.player != nil {
		t.Fatal("player should stop when a prompt appears")
	}
	if m.tiktokState.offset != 2 {
		t.Fatalf("offset = %v, want 2", m.tiktokState.offset)
	}
	if m.tiktokPanelView(100) != "" {
		t.Fatal("panel must hide while the user is being asked")
	}

	// Answered, agent working again: resume from the offset.
	m.pendingPermission = nil
	m, _ = m.syncTikTok()
	if m.tiktokState.player == nil {
		t.Fatal("should resume after the prompt is answered")
	}
	if got := (*offsets)[len(*offsets)-1]; got != 2 {
		t.Fatalf("resume offset = %v, want 2", got)
	}

	// Agent finished, waiting for input: pause and hide.
	m.pending = false
	m, _ = m.syncTikTok()
	if m.tiktokState.player != nil || m.tiktokPanelView(100) != "" {
		t.Fatal("idle should pause and hide the panel")
	}
}

func TestTikTokTickAdvancesAndFailureDisables(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	fakeTikTokPlayer(t)

	m := busyTikTokModel()
	m, _ = m.syncTikTok()
	// Current video ends cleanly: advance, loop the playlist.
	m.tiktokState.player.framesRead = 100
	m.tiktokState.player.finished = true
	m.tiktokState.ticking = true
	m, _ = m.handleTikTokTick(tiktokTickMsg{seq: m.tiktokState.tickSeq})
	if m.tiktokState.index != 1 || m.tiktokState.player != nil {
		t.Fatalf("after end: index=%d player=%v", m.tiktokState.index, m.tiktokState.player)
	}

	// Every video failing to decode disables the mode instead of
	// spinning ffmpeg forever.
	for i := 0; i < 2; i++ {
		m, _ = m.syncTikTok()
		if m.tiktokState.player == nil {
			break
		}
		m.tiktokState.player.finished = true // zero frames, zero offset
		m.tiktokState.ticking = true
		m, _ = m.handleTikTokTick(tiktokTickMsg{seq: m.tiktokState.tickSeq})
	}
	if m.tiktokState.enabled {
		t.Fatal("mode should disable after the whole playlist fails")
	}
}

func TestTikTokKeys(t *testing.T) {
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	fakeTikTokPlayer(t)

	m := busyTikTokModel()
	m, _ = m.syncTikTok()

	// Space pauses manually; panel stays, player stops on sync.
	next, _, handled := m.handleTikTokKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	if !handled || !next.tiktokState.manualPaused {
		t.Fatal("space should manual-pause")
	}
	m = next
	m, _ = m.syncTikTok()
	if m.tiktokState.player != nil || m.tiktokPanelView(100) == "" {
		t.Fatal("manual pause: player stopped, panel visible")
	}

	// n / p skip.
	next, _, handled = m.handleTikTokKey(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if !handled || next.tiktokState.index != 1 {
		t.Fatal("n should skip to next")
	}
	next, _, handled = next.handleTikTokKey(tea.KeyPressMsg{Code: 'p', Text: "p"})
	if !handled || next.tiktokState.index != 0 {
		t.Fatal("p should skip back")
	}
	m = next

	// Esc exits the mode.
	next, _, handled = m.handleTikTokKey(tea.KeyPressMsg{Code: tea.KeyEsc})
	if !handled || next.tiktokState.enabled {
		t.Fatal("esc should exit tiktok mode")
	}

	// Keys are not stolen while a prompt waits or while typing.
	m = busyTikTokModel()
	m.pendingAskUser = &pendingAskUserPrompt{}
	if _, _, handled := m.handleTikTokKey(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}); handled {
		t.Fatal("space stolen during ask_user prompt")
	}
	m.pendingAskUser = nil
	m.input.SetValue("hello")
	if _, _, handled := m.handleTikTokKey(tea.KeyPressMsg{Code: 'n', Text: "n"}); handled {
		t.Fatal("n stolen while typing")
	}
}

func TestRenderTikTokFrame(t *testing.T) {
	// 2x2: red, green / blue, white.
	frame := []byte{
		255, 0, 0, 0, 255, 0,
		0, 0, 255, 255, 255, 255,
	}
	got := renderTikTokFrame(frame, 2, 2, false)
	if strings.Count(got, "▀") != 2 {
		t.Fatalf("half blocks: %q", got)
	}
	if !strings.Contains(got, "38;2;255;0;0") || !strings.Contains(got, "48;2;0;0;255") {
		t.Fatalf("truecolor codes missing: %q", got)
	}
	if plain := renderTikTokFrame(frame, 2, 2, true); strings.Contains(plain, "\x1b[") {
		t.Fatalf("noColor must not emit ANSI: %q", plain)
	}
	if renderTikTokFrame(frame, 4, 4, false) != "" {
		t.Fatal("undersized frame should render empty")
	}
}

func TestTikTokPlayerDecodesRealVideo(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	video := filepath.Join(t.TempDir(), "clip.mp4")
	gen := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=duration=2:size=90x160:rate=24",
		"-pix_fmt", "yuv420p", video)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("generate clip: %v\n%s", err, out)
	}

	player, err := startTikTokPlayer(ffmpeg, video, 0, 18, 32)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		frame, _, finished := player.snapshot()
		if frame != nil {
			break
		}
		if finished || time.Now().After(deadline) {
			player.stop()
			t.Fatal("no frame decoded")
		}
		time.Sleep(20 * time.Millisecond)
	}
	player.stop() // must reap ffmpeg, not hang or leak it
	select {
	case <-player.done:
	default:
		t.Fatal("player goroutine still running after stop")
	}
}
