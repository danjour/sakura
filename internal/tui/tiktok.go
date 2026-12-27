package tui

import (
	"context"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"sakura/internal/config"
	"sakura/internal/i18n"
	"sakura/internal/media"
	"sakura/internal/termimage"
)

// TikTok mode (the meme): while the agent is busy, a small portrait
// video panel plays in the footer; the moment the agent asks the user
// something (permission, ask_user, spec review, any blocking modal)
// or finishes and waits for input, playback pauses and the panel
// disappears. Answering and getting back to work resumes where it
// stopped.
//
// Sources, in order of preference: explicit /tiktok arguments (local
// files/folders, or TikTok URLs downloaded once with yt-dlp into a
// cache); with no arguments, the dedicated TikTok browser profile
// (see tiktok_browser.go) when it exists and looks signed in,
// otherwise the playlist folder <config>/sakura/tiktok/. No audio
// in this version, in either source.

var (
	tiktokLookPath    = lookTikTokTool
	tiktokDefaultDir  = defaultTikTokDir
	tiktokStartPlayer = startTikTokPlayer
	tiktokRunYtDlp    = func(ctx context.Context, path string, args []string) ([]byte, error) {
		return exec.CommandContext(ctx, path, args...).Output()
	}
)

var tiktokVideoExts = map[string]bool{
	".mp4": true, ".mov": true, ".webm": true, ".mkv": true,
	".m4v": true, ".avi": true, ".gif": true,
}

type tiktokState struct {
	tiktokPicture
	side tiktokSide // see tiktok_side.go

	enabled      bool
	manualPaused bool
	playlist     []string
	index        int
	offset       float64 // resume position within playlist[index]
	player       *tiktokPlayer
	failures     int // consecutive videos ffmpeg could not decode
	downloading  int
	downloadStop []context.CancelFunc
	ticking      bool
	tickSeq      int

	// Browser source (see tiktok_browser.go). sourceBrowser picks it
	// over the playlist; browser is nil while starting or after a
	// failure that fell back to the playlist.
	sourceBrowser  bool
	browser        tiktokBrowserSession
	browserStart   context.CancelFunc
	browserStatus  tiktokBrowserStatus
	statusNotified tiktokBrowserStatus
	browserPlaying bool // last play state sent to the page
	browserPlaySet bool
	loginCmd       *exec.Cmd
	loginDone      chan struct{}
}

type tiktokBrowserStartedMsg struct {
	session tiktokBrowserSession
	err     error
}

type tiktokTickMsg struct{ seq int }

type tiktokDownloadMsg struct {
	url  string
	path string
	err  error
	side bool
}

// lookTikTokTool also finds the ffmpeg installed by `sakura ffmpeg
// download`, which is not on PATH.
func lookTikTokTool(name string) (string, error) {
	if name == "ffmpeg" {
		if path, _, ok := media.ResolveFFmpeg(); ok {
			return path, nil
		}
		return "", exec.ErrNotFound
	}
	return exec.LookPath(name)
}

func defaultTikTokDir() (string, error) {
	configDir, err := config.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(configDir, "sakura", "tiktok")
	if err := os.MkdirAll(filepath.Join(dir, "cache"), 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// tiktok returns the shared state, creating it on first use. Pointer
// receiver so the creation sticks to the caller's model copy, which
// every caller returns to the update loop.
func (m *model) tiktok() *tiktokState {
	if m.tiktokState == nil {
		m.tiktokState = &tiktokState{}
	}
	return m.tiktokState
}

// tiktokVisible reports whether the panel should be on screen: mode
// on, agent busy, and nothing waiting on the user.
func (m model) tiktokVisible() bool {
	st := m.tiktokState
	return st != nil && st.enabled && m.pending &&
		m.promptPhase() == PromptNone && m.noBlockingModal() &&
		!m.helpOverlay && !m.leaderHelpOverlay && !m.transcriptDetailed &&
		!m.subchat.active && !m.btw.active
}

func (m model) tiktokPlaying() bool {
	st := m.tiktokState
	return m.tiktokVisible() && !st.manualPaused &&
		(st.sourceBrowser || len(st.playlist) > 0)
}

// tiktokPanelDims returns panel size in terminal cells. Portrait
// 9:16: with half-block rendering a cell holds 2 vertical pixels, so
// cols ≈ rows*9/8 for square-ish pixels.
func (m model) tiktokPanelDims() (cols, rows int) {
	rows = 16
	if m.height > 0 {
		rows = m.height / 2
	}
	rows = min(max(rows, 8), 30)
	cols = rows * 9 / 8
	if m.width > 0 && cols > m.width-4 {
		cols = m.width - 4
	}
	if cols < 10 {
		cols = 10
	}
	return cols, rows
}

// Pixels per cell for real images. Windows Terminal lays sixels out on
// this grid whatever the font; Kitty scales to the cells anyway.
const (
	tiktokCellWidth   = 10
	tiktokCellHeight  = 20
	tiktokImageID     = uint32(0xC0D0)
	tiktokSideImageID = tiktokImageID + 1
)

// tiktokImageMode reports whether the panel can show real pixels instead
// of half-block characters.
func (m model) tiktokImageMode() bool {
	return m.altScreen && !m.noColor && m.tiktokRenderer.Support().Supported()
}

// tiktokFrameDims is the pixel size of the frames the panel needs.
func (m model) tiktokFrameDims() (width, height int) {
	cols, rows := m.tiktokPanelDims()
	if m.tiktokImageMode() {
		return cols * tiktokCellWidth, rows * tiktokCellHeight
	}
	return cols, rows * 2
}

// newTikTokRenderer returns nil, meaning half-blocks, where a video would
// not work: other sixel terminals need their real cell size, and iTerm2
// would write every frame to disk.
func newTikTokRenderer(support termimage.ImageSupport, getenv func(string) string) *termimage.ImageRenderer {
	if support.Protocol == termimage.ImageProtocolKitty ||
		support.Protocol == termimage.ImageProtocolSixel && getenv("WT_SESSION") != "" {
		return termimage.NewImageRenderer(support)
	}
	return nil
}

// tiktokPicture is the newest frame of one video, kept as an image too
// when the panel shows real pixels.
type tiktokPicture struct {
	lastFrame   []byte
	frameWidth  int
	frameHeight int
	drawn       *termimage.Animation // drawnFrame as an image
	drawnFrame  []byte
}

func (p *tiktokPicture) fits(width, height int) bool {
	return len(p.lastFrame) > 0 && p.frameWidth == width && p.frameHeight == height
}

// animation converts the frame once, however often the view is drawn.
func (p *tiktokPicture) animation() *termimage.Animation {
	if p.drawn == nil || !sameTikTokFrame(p.drawnFrame, p.lastFrame) {
		picture := image.NewNRGBA(image.Rect(0, 0, p.frameWidth, p.frameHeight))
		for i := 0; i < p.frameWidth*p.frameHeight; i++ {
			copy(picture.Pix[i*4:], p.lastFrame[i*3:i*3+3])
			picture.Pix[i*4+3] = 255
		}
		p.drawn, _ = termimage.ThumbnailAnimation(picture)
		p.drawnFrame = p.lastFrame
	}
	return p.drawn
}

// cells draws the picture as rows of exactly cols cells: blank where a real
// image goes on top, a placeholder until the first frame.
func (p *tiktokPicture) cells(m model, cols, rows int) []string {
	width, height := m.tiktokFrameDims()
	ready := p.fits(width, height)
	if ready && !m.tiktokImageMode() {
		return strings.Split(renderTikTokFrame(p.lastFrame, cols, rows*2, m.noColor), "\n")
	}
	lines := make([]string, rows)
	for i := range lines {
		text := ""
		if !ready && i == rows/2 {
			text = i18n.T("tui.tiktok.loading")
		}
		lines[i] = fitStyledLine(sakuraTheme.faint.Render(text), cols)
		lines[i] += strings.Repeat(" ", max(0, cols-lipgloss.Width(lines[i])))
	}
	return lines
}

func sameTikTokFrame(a, b []byte) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (m model) dispatchTikTokCommand(command parsedCommand) (tea.Model, tea.Cmd) {
	return m.handleTikTokCommand(command.text)
}

func (m model) handleTikTokCommand(args string) (tea.Model, tea.Cmd) {
	st := m.tiktok()
	fields := strings.Fields(args)

	if len(fields) == 1 && (fields[0] == "off" || fields[0] == "stop") {
		return m.disableTikTok(), nil
	}
	if len(fields) == 1 && fields[0] == "login" {
		return m.handleTikTokLogin(), nil
	}
	if len(fields) == 0 && st.enabled {
		return m.disableTikTok(), nil
	}

	if len(fields) > 0 && fields[0] == "subway" {
		return m.handleTikTokSide(fields[1:])
	}

	dir, dirErr := tiktokDefaultDir()

	// Browser source: explicit `/tiktok browser`, or plain `/tiktok`
	// when the dedicated profile exists and looks signed in. The
	// playlist folder stays as fallback (and `/tiktok local` forces
	// it), explicit file/URL arguments always mean playlist.
	forceBrowser := len(fields) == 1 && (fields[0] == "browser" || fields[0] == "feed")
	forceLocal := len(fields) == 1 && (fields[0] == "local" || fields[0] == "pasta" || fields[0] == "folder")
	if forceBrowser || (len(fields) == 0 && dirErr == nil &&
		tiktokBrowserHasSession(tiktokBrowserProfileDir(dir)) && tiktokFindChrome() != "") {
		return m.enableTikTokBrowser(dir, dirErr, forceBrowser)
	}
	// Nothing to play yet: connecting the account is the way in.
	if len(fields) == 0 && dirErr == nil && tiktokFindChrome() != "" && len(scanTikTokPlaylist(dir)) == 0 {
		return m.handleTikTokLogin(), nil
	}
	if forceLocal {
		fields = nil
	}

	if _, err := tiktokLookPath("ffmpeg"); err != nil {
		return m.appendSystemNotice(i18n.T("tui.tiktok.noFFmpeg", media.FFmpegMissingHint(tuiFFmpegGOOS, tuiFFmpegGOARCH))), nil
	}

	var files, urls, bad []string
	if len(fields) == 0 {
		if dirErr == nil {
			files = scanTikTokPlaylist(dir)
		}
	} else {
		for _, field := range fields {
			if isTikTokURL(field) {
				urls = append(urls, field)
				continue
			}
			found := resolveTikTokPath(field, m.cwd)
			if len(found) == 0 {
				bad = append(bad, field)
			}
			files = append(files, found...)
		}
	}
	for _, path := range bad {
		m = m.appendSystemNotice(i18n.T("tui.tiktok.badPath", path))
	}

	var cmds []tea.Cmd
	if len(urls) > 0 {
		ytDlpPath, err := tiktokLookPath("yt-dlp")
		if err != nil {
			m = m.appendSystemNotice(i18n.T("tui.tiktok.noYtDlp"))
			urls = nil
		} else if dirErr != nil {
			m = m.appendSystemNotice(i18n.T("tui.tiktok.badPath", dirErr.Error()))
			urls = nil
		} else {
			for _, url := range urls {
				m = m.appendSystemNotice(i18n.T("tui.tiktok.downloading", url))
				cmds = append(cmds, m.startTikTokDownload(ytDlpPath, url, tiktokDownloadArgs(url, filepath.Join(dir, "cache")), false))
			}
		}
	}

	if len(files) == 0 && len(urls) == 0 {
		if !st.enabled {
			where := dir
			if where == "" {
				where = "<config>/sakura/tiktok"
			}
			m = m.appendSystemNotice(i18n.T("tui.tiktok.empty", where))
		}
		return m, batchCommands(cmds...)
	}

	// Switching to the playlist closes any browser session.
	m.closeTikTokBrowser()
	st.sourceBrowser = false
	if len(files) > 0 {
		st.playlist = files
		st.index = 0
		st.offset = 0
		st.lastFrame = nil
		st.failures = 0
	}
	if !st.enabled && dirErr == nil {
		st.side.load(scanTikTokPlaylist(tiktokSideDir(dir)))
	}
	st.enabled = true
	st.manualPaused = false
	m = m.appendSystemNotice(i18n.T("tui.tiktok.on", len(st.playlist)+len(urls)))
	return m, batchCommands(cmds...)
}

// handleTikTokLogin opens the dedicated profile in a visible window
// for a one-time sign-in. Sakura never sees the password; the
// session persists in the profile for headless playback later.
func (m model) handleTikTokLogin() model {
	st := m.tiktok()
	chromePath := tiktokFindChrome()
	if chromePath == "" {
		return m.appendSystemNotice(i18n.T("tui.tiktok.noChrome"))
	}
	dir, err := tiktokDefaultDir()
	if err != nil {
		return m.appendSystemNotice(i18n.T("tui.tiktok.badPath", err.Error()))
	}
	if m.tiktokLoginRunning() {
		return m.appendSystemNotice(i18n.T("tui.tiktok.loginAlreadyOpen"))
	}
	// The profile can only be open in one Chrome at a time.
	m.closeTikTokBrowser()
	if st.enabled && st.sourceBrowser {
		st.enabled = false
		st.sourceBrowser = false
	}
	cmd, err := tiktokStartLogin(chromePath, tiktokBrowserProfileDir(dir))
	if err != nil {
		return m.appendSystemNotice(i18n.T("tui.tiktok.browserFailed", err.Error()))
	}
	st.loginCmd = cmd
	st.loginDone = make(chan struct{})
	done := st.loginDone
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	return m.appendSystemNotice(i18n.T("tui.tiktok.loginOpened"))
}

func (m model) tiktokLoginRunning() bool {
	st := m.tiktokState
	if st == nil || st.loginDone == nil {
		return false
	}
	select {
	case <-st.loginDone:
		return false
	default:
		return true
	}
}

// enableTikTokBrowser turns the mode on with the browser source and
// kicks off the async Chrome startup. With force=false it is only
// called when a signed-in profile and Chrome are known to exist.
func (m model) enableTikTokBrowser(dir string, dirErr error, force bool) (tea.Model, tea.Cmd) {
	st := m.tiktok()
	if dirErr != nil {
		return m.appendSystemNotice(i18n.T("tui.tiktok.badPath", dirErr.Error())), nil
	}
	chromePath := tiktokFindChrome()
	if chromePath == "" {
		m = m.appendSystemNotice(i18n.T("tui.tiktok.noChrome"))
		if !force {
			return m, nil
		}
		// Forced but impossible: fall back to the playlist folder.
		return m.handleTikTokCommand("local")
	}
	if m.tiktokLoginRunning() {
		return m.appendSystemNotice(i18n.T("tui.tiktok.loginCloseFirst")), nil
	}
	m.stopTikTokPlayer(false)
	st.sourceBrowser = true
	st.enabled = true
	st.manualPaused = false
	st.lastFrame = nil
	st.browserStatus = tiktokBrowserLoading
	st.statusNotified = tiktokBrowserLoading
	// Keep the playlist scanned as a fallback if the browser dies.
	st.playlist = scanTikTokPlaylist(dir)
	st.side.load(scanTikTokPlaylist(tiktokSideDir(dir)))
	st.index = 0
	st.offset = 0
	m = m.appendSystemNotice(i18n.T("tui.tiktok.browserOn"))
	if st.browser != nil || st.browserStart != nil {
		return m, nil
	}
	return m, m.startTikTokBrowser(chromePath, tiktokBrowserProfileDir(dir))
}

func (m model) startTikTokBrowser(chromePath, profileDir string) tea.Cmd {
	st := m.tiktok()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	st.browserStart = cancel
	return func() tea.Msg {
		defer cancel()
		session, err := tiktokStartBrowserSession(ctx, chromePath, profileDir)
		return tiktokBrowserStartedMsg{session: session, err: err}
	}
}

func (m model) handleTikTokBrowserStarted(msg tiktokBrowserStartedMsg) (model, tea.Cmd) {
	st := m.tiktok()
	st.browserStart = nil
	if !st.enabled || !st.sourceBrowser {
		// Mode was turned off (or source switched) while Chrome was
		// starting: do not leak the session.
		if msg.session != nil {
			msg.session.close()
		}
		return m, nil
	}
	if msg.err != nil || msg.session == nil {
		reason := ""
		if msg.err != nil {
			reason = msg.err.Error()
		}
		return m.tiktokBrowserFailed(reason)
	}
	st.browser = msg.session
	st.browserPlaySet = false
	m.setTikTokBrowserPlaying(m.tiktokPlaying())
	return m, nil
}

// tiktokBrowserFailed falls back to the playlist folder when it has
// videos, otherwise turns the mode off. Either way it says why.
func (m model) tiktokBrowserFailed(reason string) (model, tea.Cmd) {
	st := m.tiktok()
	m.closeTikTokBrowser()
	m = m.appendSystemNotice(i18n.T("tui.tiktok.browserFailed", reason))
	if len(st.playlist) > 0 {
		st.sourceBrowser = false
		st.lastFrame = nil
		return m.appendSystemNotice(i18n.T("tui.tiktok.browserFallback", len(st.playlist))), nil
	}
	st.enabled = false
	st.sourceBrowser = false
	return m, nil
}

// setTikTokBrowserPlaying sends play/pause to the page only when
// the desired state actually changes; syncTikTok runs after every
// update and must not spam Runtime.evaluate.
func (m model) setTikTokBrowserPlaying(playing bool) {
	st := m.tiktokState
	if st == nil || st.browser == nil {
		return
	}
	if st.browserPlaySet && st.browserPlaying == playing {
		return
	}
	st.browserPlaySet = true
	st.browserPlaying = playing
	st.browser.setPlaying(playing)
}

func (m model) closeTikTokBrowser() {
	st := m.tiktokState
	if st == nil {
		return
	}
	if st.browserStart != nil {
		st.browserStart()
		st.browserStart = nil
	}
	if st.browser != nil {
		st.browser.close()
		st.browser = nil
	}
	st.browserPlaySet = false
}

func (m model) disableTikTok() model {
	st := m.tiktok()
	st.enabled = false
	st.manualPaused = false
	st.sourceBrowser = false
	m.stopTikTokPlayer(false)
	m.closeTikTokBrowser()
	return m.appendSystemNotice(i18n.T("tui.tiktok.off"))
}

// stopTikTokPlayer kills the ffmpeg child. With saveOffset the
// playback position is kept for resume; without it the next play
// starts the current video from the top.
func (m model) stopTikTokPlayer(saveOffset bool) {
	st := m.tiktokState
	if st == nil || st.player == nil {
		return
	}
	if saveOffset {
		st.offset = st.player.elapsed()
	} else {
		st.offset = 0
	}
	st.player.stop()
	st.player = nil
}

// shutdownTikTok is the quit path: no ffmpeg, yt-dlp or Chrome
// child outlives the TUI.
func (m model) shutdownTikTok() {
	st := m.tiktokState
	if st == nil {
		return
	}
	st.enabled = false
	st.side.stop(false)
	m.stopTikTokPlayer(false)
	m.closeTikTokBrowser()
	for _, cancel := range st.downloadStop {
		cancel()
	}
	st.downloadStop = nil
	if m.tiktokLoginRunning() && st.loginCmd != nil && st.loginCmd.Process != nil {
		_ = st.loginCmd.Process.Kill()
	}
}

// syncTikTokMain reconciles playback with the agent state after every
// update: busy + nobody waiting on the user = playing; prompt, modal
// or idle = paused and hidden. It also owns the frame tick chain.
func (m model) syncTikTokMain() (model, tea.Cmd) {
	st := m.tiktokState
	if st == nil || !st.enabled {
		return m, nil
	}
	if st.sourceBrowser {
		// The browser session stays alive while the mode is on (so
		// resuming is instant), but the video itself pauses in the
		// page whenever the panel hides or the user pauses manually.
		m.setTikTokBrowserPlaying(m.tiktokPlaying())
		if m.tiktokVisible() {
			return m, m.tiktokTickCmd()
		}
		return m, nil
	}
	if !m.tiktokPlaying() {
		// Pause (keeping the offset) whenever we stop being visible
		// or the user paused manually.
		m.stopTikTokPlayer(true)
		return m, nil
	}

	width, height := m.tiktokFrameDims()
	if st.player != nil && (st.player.width != width || st.player.height != height) {
		m.stopTikTokPlayer(true) // terminal resized: restart at new size
	}
	if st.player == nil {
		ffmpegPath, err := tiktokLookPath("ffmpeg")
		if err != nil {
			st.enabled = false
			return m.appendSystemNotice(i18n.T("tui.tiktok.noFFmpeg", media.FFmpegMissingHint(tuiFFmpegGOOS, tuiFFmpegGOARCH))), nil
		}
		player, err := tiktokStartPlayer(ffmpegPath, st.playlist[st.index], st.offset, width, height)
		if err != nil {
			return m.tiktokAdvanceAfterFailure()
		}
		st.player = player
	}
	return m, m.tiktokTickCmd()
}

func (m model) tiktokTickCmd() tea.Cmd {
	st := m.tiktokState
	if st == nil || st.ticking {
		return nil
	}
	st.ticking = true
	st.tickSeq++
	seq := st.tickSeq
	return tea.Tick(time.Second/tiktokFPS, func(time.Time) tea.Msg {
		return tiktokTickMsg{seq: seq}
	})
}

func (m model) handleTikTokTick(msg tiktokTickMsg) (model, tea.Cmd) {
	st := m.tiktokState
	if st == nil || msg.seq != st.tickSeq {
		return m, nil
	}
	before, beforeSide := st.lastFrame, st.side.lastFrame
	m, cmd := m.advanceTikTok()
	st.side.advance()
	if m.tiktokImageMode() && (!sameTikTokFrame(before, st.lastFrame) || !sameTikTokFrame(beforeSide, st.side.lastFrame)) {
		// The text did not change, so ask for a write to carry the image.
		cmd = batchCommands(cmd, tea.Raw(imageFlushFrame))
	}
	return m, cmd
}

// advanceTikTok takes the newest frame and moves on when a video ends.
func (m model) advanceTikTok() (model, tea.Cmd) {
	st := m.tiktokState
	st.ticking = false
	if st.sourceBrowser {
		return m.handleTikTokBrowserTick()
	}
	if st.player == nil {
		return m, nil
	}
	frame, framesRead, finished := st.player.snapshot()
	if frame != nil {
		st.lastFrame = frame
		st.frameWidth = st.player.width
		st.frameHeight = st.player.height
		st.failures = 0
	}
	if !finished {
		return m, nil // syncTikTokMain schedules the next tick
	}
	// Video ended (or never decoded). A resume offset past the end
	// also lands here with zero frames: that is an ending, not a
	// decode failure.
	endedCleanly := framesRead > 0 || st.offset > 0
	m.stopTikTokPlayer(false)
	if endedCleanly {
		st.index = (st.index + 1) % len(st.playlist)
		st.lastFrame = nil
		return m, nil
	}
	return m.tiktokAdvanceAfterFailure()
}

// handleTikTokBrowserTick pulls the latest screencast frame into
// the panel and surfaces login-wall/captcha/no-video status once
// per change, instead of spamming a notice every tick.
func (m model) handleTikTokBrowserTick() (model, tea.Cmd) {
	st := m.tiktokState
	if st.browser == nil {
		return m, nil // still starting; the started msg will sync
	}
	width, height := m.tiktokFrameDims()
	frame, status, err := st.browser.snapshot(width, height)
	if err != nil {
		return m.tiktokBrowserFailed(err.Error())
	}
	st.browserStatus = status
	if frame != nil {
		st.lastFrame = frame
		st.frameWidth = width
		st.frameHeight = height
	}
	if status != st.statusNotified {
		st.statusNotified = status
		switch status {
		case tiktokBrowserLoginWall:
			return m.appendSystemNotice(i18n.T("tui.tiktok.loginWall")), nil
		case tiktokBrowserCaptcha:
			return m.appendSystemNotice(i18n.T("tui.tiktok.captcha")), nil
		case tiktokBrowserNoVideo:
			return m.appendSystemNotice(i18n.T("tui.tiktok.noVideo")), nil
		}
	}
	return m, nil
}

func (m model) tiktokAdvanceAfterFailure() (model, tea.Cmd) {
	st := m.tiktok()
	st.failures++
	if st.failures >= len(st.playlist) {
		st.enabled = false
		m.stopTikTokPlayer(false)
		return m.appendSystemNotice(i18n.T("tui.tiktok.allFailed")), nil
	}
	st.index = (st.index + 1) % len(st.playlist)
	st.offset = 0
	st.lastFrame = nil
	return m, nil
}

func (m model) handleTikTokDownload(msg tiktokDownloadMsg) (model, tea.Cmd) {
	st := m.tiktok()
	if st.downloading > 0 {
		st.downloading--
	}
	if msg.side {
		st.side.downloading = false
	}
	if msg.err != nil || msg.path == "" {
		reason := ""
		if msg.err != nil {
			reason = msg.err.Error()
		}
		return m.appendSystemNotice(i18n.T("tui.tiktok.downloadFailed", msg.url, reason)), nil
	}
	if msg.side {
		st.side.load([]string{msg.path})
		return m.appendSystemNotice(i18n.T("tui.tiktok.subwayOn")), nil
	}
	for _, existing := range st.playlist {
		if existing == msg.path {
			return m, nil
		}
	}
	st.playlist = append(st.playlist, msg.path)
	return m.appendSystemNotice(i18n.T("tui.tiktok.downloaded", filepath.Base(msg.path))), nil
}

func (m model) startTikTokDownload(ytDlpPath, url string, args []string, side bool) tea.Cmd {
	st := m.tiktok()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	st.downloadStop = append(st.downloadStop, cancel)
	st.downloading++
	return func() tea.Msg {
		defer cancel()
		out, err := tiktokDownload(ctx, ytDlpPath, args)
		if err != nil {
			return tiktokDownloadMsg{url: url, side: side, err: err}
		}
		lines := strings.Fields(strings.TrimSpace(string(out)))
		if len(lines) == 0 {
			return tiktokDownloadMsg{url: url, side: side, err: errTikTokDownloadNoPath}
		}
		path := lines[len(lines)-1]
		if _, err := os.Stat(path); err != nil {
			return tiktokDownloadMsg{url: url, side: side, err: err}
		}
		return tiktokDownloadMsg{url: url, side: side, path: path}
	}
}

// tiktokDownload runs yt-dlp. YouTube answers 403 at random to links it has
// just handed out, and a new run gets a new link.
func tiktokDownload(ctx context.Context, ytDlpPath string, args []string) ([]byte, error) {
	for attempt := 1; ; attempt++ {
		out, err := tiktokRunYtDlp(ctx, ytDlpPath, args)
		if err == nil {
			return out, nil
		}
		err = tiktokDownloadError(err)
		if attempt == 3 || ctx.Err() != nil || !strings.Contains(err.Error(), "403") {
			return nil, err
		}
	}
}

// tiktokDownloadError prefers what yt-dlp said over "exit status 1".
func tiktokDownloadError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if text := strings.TrimSpace(string(exit.Stderr)); text != "" {
			return errors.New(strings.TrimSpace(text[strings.LastIndexByte(text, '\n')+1:]))
		}
	}
	return err
}

var errTikTokDownloadNoPath = &tiktokError{"yt-dlp printed no file path"}

type tiktokError struct{ msg string }

func (e *tiktokError) Error() string { return e.msg }

func tiktokDownloadArgs(url, cacheDir string) []string {
	return []string{
		"--no-playlist",
		"--no-warnings",
		"-f", "b[ext=mp4]/bv*+ba/b",
		"--merge-output-format", "mp4",
		"-o", filepath.Join(cacheDir, "%(id)s.%(ext)s"),
		"--print", "after_move:filepath",
		"--", url,
	}
}

func isTikTokURL(field string) bool {
	return strings.HasPrefix(field, "https://") || strings.HasPrefix(field, "http://")
}

// scanTikTokPlaylist lists videos in the playlist folder plus its
// yt-dlp cache subfolder, sorted for a stable order.
func scanTikTokPlaylist(dir string) []string {
	var files []string
	for _, sub := range []string{dir, filepath.Join(dir, "cache")} {
		entries, err := os.ReadDir(sub)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !tiktokVideoExts[strings.ToLower(filepath.Ext(entry.Name()))] {
				continue
			}
			files = append(files, filepath.Join(sub, entry.Name()))
		}
	}
	sort.Strings(files)
	return files
}

// resolveTikTokPath expands one /tiktok argument: a video file, or a
// folder scanned recursively for videos.
func resolveTikTokPath(field, cwd string) []string {
	path := field
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if !info.IsDir() {
		if tiktokVideoExts[strings.ToLower(filepath.Ext(path))] {
			return []string{path}
		}
		return nil
	}
	var files []string
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() && tiktokVideoExts[strings.ToLower(filepath.Ext(p))] {
			files = append(files, p)
		}
		if len(files) >= 500 {
			return filepath.SkipAll
		}
		return nil
	})
	sort.Strings(files)
	return files
}

// handleTikTokKey intercepts the meme keys. It only fires with an
// empty composer and nothing waiting on the user, so normal typing
// (including answering prompts) is never stolen.
func (m model) handleTikTokKey(msg tea.KeyPressMsg) (model, tea.Cmd, bool) {
	st := m.tiktokState
	if st == nil || !st.enabled || m.composerValue() != "" || m.suggestionsActive() {
		return m, nil, false
	}
	if keyIs(msg, tea.KeyEsc) {
		if m.promptPhase() != PromptNone || !m.noBlockingModal() || m.cancelConfirmActive || m.clearConfirmActive {
			return m, nil, false
		}
		return m.disableTikTok(), nil, true
	}
	if !m.tiktokVisible() || keyHasMod(msg, tea.ModCtrl) || keyHasMod(msg, tea.ModAlt) {
		return m, nil, false
	}
	switch {
	case keyIs(msg, tea.KeySpace):
		st.manualPaused = !st.manualPaused
		if st.sourceBrowser {
			m.setTikTokBrowserPlaying(m.tiktokPlaying())
		}
		return m, nil, true
	case keyText(msg) == "n":
		m.tiktokSkip(1)
		return m, nil, true
	case keyText(msg) == "p":
		m.tiktokSkip(-1)
		return m, nil, true
	}
	return m, nil, false
}

func (m model) tiktokSkip(delta int) {
	st := m.tiktok()
	if st.sourceBrowser {
		if st.browser != nil {
			if delta >= 0 {
				st.browser.next()
			} else {
				st.browser.prev()
			}
		}
		return
	}
	if len(st.playlist) == 0 {
		return
	}
	m.stopTikTokPlayer(false)
	st.index = (st.index + delta + len(st.playlist)) % len(st.playlist)
	st.offset = 0
	st.lastFrame = nil
	st.failures = 0
}

// tiktokPanelView renders the footer panel, or "" when hidden.
func (m model) tiktokPanelView(width int) string {
	if !m.tiktokVisible() {
		return ""
	}
	st := m.tiktokState
	cols, rows := m.tiktokPanelDims()

	name := ""
	if st.sourceBrowser {
		name = i18n.T("tui.tiktok.forYou")
	} else if len(st.playlist) > 0 {
		name = filepath.Base(st.playlist[st.index])
	}
	title := i18n.T("tui.tiktok.title")
	if name != "" {
		title += " · " + name
	}
	if !st.sourceBrowser && len(st.playlist) > 1 {
		title += " (" + strconv.Itoa(st.index+1) + "/" + strconv.Itoa(len(st.playlist)) + ")"
	}
	if st.manualPaused {
		title += " · " + i18n.T("tui.tiktok.paused")
	}
	title += " · " + i18n.T("tui.tiktok.hint")

	var lines []string
	lines = append(lines, fitStyledLine("  "+sakuraTheme.faint.Render(title), width))
	side := []string(nil)
	if m.tiktokSideShown() {
		side = st.side.cells(m, cols, rows)
	}
	for i, line := range st.cells(m, cols, rows) {
		line = "  " + line
		if side != nil {
			line += strings.Repeat(" ", tiktokSideGap) + side[i]
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
