package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"sakura/internal/localcontrol"
)

// Browser source for /tiktok: a dedicated Chrome/Chromium profile
// (only for TikTok, under <config>/sakura/tiktok/browser-profile)
// driven over CDP. `/tiktok login` opens that profile in a visible
// window so the user can sign in once — Sakura never sees or asks
// for the password; the session persists in the profile. Playback
// runs the same profile headless on the For You feed and renders
// Page.startScreencast frames into the half-block panel.
//
// Headless was chosen over an offscreen headed window: no window
// stealing focus, no display requirement, works the same on Windows,
// macOS and Linux. The trade-off is audio — headless Chrome has no
// speaker output, so browser mode is eyes-only like playlist mode.
//
// Nothing here tries to evade TikTok's anti-bot checks: if a captcha
// or login wall shows up, the mode says so and suggests
// `/tiktok login` instead of retrying aggressively.

const (
	tiktokForYouURL = "https://www.tiktok.com/foryou"
	tiktokLoginURL  = "https://www.tiktok.com/login"
)

var (
	tiktokFindChrome          = localcontrol.FindChromeExecutable
	tiktokStartBrowserSession = startTikTokBrowserSession
	tiktokStartLogin          = startTikTokLogin
)

type tiktokBrowserStatus int

const (
	tiktokBrowserLoading tiktokBrowserStatus = iota
	tiktokBrowserPlaying
	tiktokBrowserPaused
	tiktokBrowserLoginWall
	tiktokBrowserCaptcha
	tiktokBrowserNoVideo
	tiktokBrowserDead
)

// tiktokBrowserSession is the seam the TUI state talks to; tests
// substitute a fake, production uses the CDP session below.
type tiktokBrowserSession interface {
	// snapshot converts the latest screencast frame to RGB24 at that
	// pixel size. frame is nil until the first frame arrives, and the
	// same slice while the picture has not changed.
	snapshot(width, height int) (frame []byte, status tiktokBrowserStatus, err error)
	setPlaying(playing bool)
	next()
	prev()
	close()
}

func tiktokBrowserProfileDir(tiktokDir string) string {
	return filepath.Join(tiktokDir, "browser-profile")
}

// tiktokBrowserHasSession reports whether the dedicated profile
// looks signed in (a cookies store exists). It never reads cookie
// contents — existence only, to decide if browser mode is worth
// preferring over the playlist folder.
func tiktokBrowserHasSession(profileDir string) bool {
	for _, rel := range []string{
		filepath.Join("Default", "Network", "Cookies"),
		filepath.Join("Default", "Cookies"),
	} {
		if info, err := os.Stat(filepath.Join(profileDir, rel)); err == nil && info.Size() > 0 {
			return true
		}
	}
	return false
}

func tiktokChromeBaseArgs(profileDir string) []string {
	return []string{
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-dev-shm-usage",
		"--hide-scrollbars",
		"--window-size=500,800",
	}
}

// tiktokBrowserArgs launches the hidden playback browser. The debug
// port is ephemeral and bound to localhost only; the chosen port is
// read back from the profile's DevToolsActivePort file.
func tiktokBrowserArgs(profileDir string) []string {
	args := tiktokChromeBaseArgs(profileDir)
	return append(args,
		"--headless=new",
		"--remote-debugging-address=127.0.0.1",
		"--remote-debugging-port=0",
		"--autoplay-policy=no-user-gesture-required",
		tiktokForYouURL,
	)
}

// tiktokLoginArgs launches the visible sign-in window. No remote
// debugging here on purpose: nothing needs to drive the login page.
func tiktokLoginArgs(profileDir string) []string {
	return append(tiktokChromeBaseArgs(profileDir), tiktokLoginURL)
}

func startTikTokLogin(chromePath, profileDir string) (*exec.Cmd, error) {
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return nil, err
	}
	cmd := exec.Command(chromePath, tiktokLoginArgs(profileDir)...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

type tiktokScaledKey struct {
	img           image.Image
	rect          tiktokRect
	width, height int
}

type tiktokCDPSession struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	cdp    *cdpClient
	done   chan struct{}

	desiredPlaying atomic.Bool
	closed         atomic.Bool

	mu          sync.Mutex
	latestImage image.Image
	videoRect   tiktokRect
	scaled      []byte // last snapshot, reused until its key changes
	scaledKey   tiktokScaledKey
	status      tiktokBrowserStatus
	deadErr     error
	noVideoAt   time.Time
	lastAdvance time.Time
	lastPlayTry time.Time
}

func startTikTokBrowserSession(ctx context.Context, chromePath, profileDir string) (tiktokBrowserSession, error) {
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return nil, err
	}
	// A stale DevToolsActivePort from a previous run would point at
	// a dead (or worse, someone else's) port.
	_ = os.Remove(filepath.Join(profileDir, "DevToolsActivePort"))

	runCtx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(runCtx, chromePath, tiktokBrowserArgs(profileDir)...)
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	s := &tiktokCDPSession{
		cmd:    cmd,
		cancel: cancel,
		done:   make(chan struct{}),
		status: tiktokBrowserLoading,
	}
	// Reap Chrome whenever it exits, however it exits.
	go func() {
		_ = cmd.Wait()
		close(s.done)
	}()

	wsURL, err := s.waitForPageTarget(ctx, profileDir)
	if err != nil {
		s.close()
		return nil, err
	}
	cdp, err := dialCDP(ctx, wsURL)
	if err != nil {
		s.close()
		return nil, err
	}
	s.cdp = cdp

	// Portrait viewport so the feed fills the panel instead of
	// showing the desktop sidebar layout.
	_, _ = cdp.call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": 500, "height": 800, "deviceScaleFactor": 1, "mobile": false,
	})
	if err := cdp.startScreencast(ctx, 500, 800, s.onScreencastFrame); err != nil {
		s.close()
		return nil, err
	}
	go s.watchdog()
	return s, nil
}

// waitForPageTarget polls DevToolsActivePort, then /json/list, until
// the For You page target exposes a websocket URL. It fails fast if
// Chrome exits (e.g. the profile is already open in the login
// window, in which case Chrome hands off and this process dies).
func (s *tiktokCDPSession) waitForPageTarget(ctx context.Context, profileDir string) (string, error) {
	deadline := time.Now().Add(20 * time.Second)
	portFile := filepath.Join(profileDir, "DevToolsActivePort")
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-s.done:
			return "", errors.New("chrome exited during startup (profile already open?)")
		default:
		}
		if time.Now().After(deadline) {
			return "", errors.New("chrome did not expose a debug port in time")
		}
		if raw, err := os.ReadFile(portFile); err == nil {
			lines := strings.Fields(string(raw))
			if len(lines) > 0 {
				if port, err := strconv.Atoi(lines[0]); err == nil && port > 0 {
					if wsURL, err := tiktokPageTargetWS(ctx, port); err == nil && wsURL != "" {
						return wsURL, nil
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func tiktokPageTargetWS(ctx context.Context, port int) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet,
		fmt.Sprintf("http://127.0.0.1:%d/json/list", port), nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	var targets []struct {
		Type                 string `json:"type"`
		URL                  string `json:"url"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.Unmarshal(body, &targets); err != nil {
		return "", err
	}
	for _, target := range targets {
		if target.Type == "page" && target.WebSocketDebuggerURL != "" {
			return target.WebSocketDebuggerURL, nil
		}
	}
	return "", nil
}

func (s *tiktokCDPSession) onScreencastFrame(jpeg []byte) {
	img, err := decodeTikTokJPEG(jpeg)
	if err != nil {
		return
	}
	s.mu.Lock()
	s.latestImage = img
	s.mu.Unlock()
}

func (s *tiktokCDPSession) snapshot(width, height int) ([]byte, tiktokBrowserStatus, error) {
	s.mu.Lock()
	key := tiktokScaledKey{img: s.latestImage, rect: s.videoRect, width: width, height: height}
	status, deadErr := s.status, s.deadErr
	s.mu.Unlock()
	select {
	case <-s.done:
		if deadErr == nil {
			deadErr = errors.New("chrome exited")
		}
		return nil, tiktokBrowserDead, deadErr
	default:
	}
	if key.img == nil {
		return nil, status, nil
	}
	if key != s.scaledKey { // only the UI goroutine takes snapshots
		s.scaled = tiktokFrameToRGB(cropTikTokPage(key.img, key.rect), width, height)
		s.scaledKey = key
	}
	return s.scaled, status, nil
}

func (s *tiktokCDPSession) setPlaying(playing bool) {
	s.desiredPlaying.Store(playing)
	if playing {
		s.evalAsync(tiktokPlayJS)
	} else {
		s.evalAsync(tiktokPauseJS)
	}
}

func (s *tiktokCDPSession) next() { s.evalAsync(tiktokNextJS) }
func (s *tiktokCDPSession) prev() { s.evalAsync(tiktokPrevJS) }

func (s *tiktokCDPSession) evalAsync(expression string) {
	if s.closed.Load() || s.cdp == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = s.cdp.evaluate(ctx, expression)
	}()
}

// close kills Chrome and the websocket. Idempotent; nothing outlives
// the TUI.
func (s *tiktokCDPSession) close() {
	if !s.closed.CompareAndSwap(false, true) {
		return
	}
	if s.cdp != nil {
		s.cdp.close()
	}
	s.cancel()
	select {
	case <-s.done:
	case <-time.After(3 * time.Second):
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		<-s.done
	}
}

type tiktokPageState struct {
	HasVideo  bool    `json:"hasVideo"`
	Paused    bool    `json:"paused"`
	Ended     bool    `json:"ended"`
	Current   float64 `json:"current"`
	Duration  float64 `json:"duration"`
	LoginWall bool    `json:"loginWall"`
	Captcha   bool    `json:"captcha"`

	Rect tiktokRect `json:"rect"`
}

// watchdog polls the page a few times a second: auto-advance when a
// video ends, keep play/pause in sync with what the TUI wants, and
// surface login-wall/captcha/no-video status. It never retries
// aggressively against a wall — it just reports it.
func (s *tiktokCDPSession) watchdog() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			s.mu.Lock()
			if s.deadErr == nil {
				s.deadErr = errors.New("chrome exited")
			}
			s.status = tiktokBrowserDead
			s.mu.Unlock()
			return
		case <-ticker.C:
		}
		if s.closed.Load() {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		raw, err := s.cdp.evaluate(ctx, tiktokStateJS)
		cancel()
		if err != nil {
			continue // page navigating; next tick will tell
		}
		var state tiktokPageState
		if err := json.Unmarshal([]byte(raw), &state); err != nil {
			continue
		}
		s.applyPageState(state, time.Now())
	}
}

func (s *tiktokCDPSession) applyPageState(state tiktokPageState, now time.Time) {
	desired := s.desiredPlaying.Load()

	s.mu.Lock()
	switch rect, ok := state.Rect.onScreen(); {
	case state.Captcha || state.LoginWall:
		s.videoRect = tiktokRect{} // show the page: the wall is what matters
	case ok:
		s.videoRect = rect
	}
	switch {
	case state.Captcha:
		s.status = tiktokBrowserCaptcha
	case state.LoginWall:
		s.status = tiktokBrowserLoginWall
	case !state.HasVideo:
		if s.noVideoAt.IsZero() {
			s.noVideoAt = now
		}
		if now.Sub(s.noVideoAt) > 8*time.Second {
			s.status = tiktokBrowserNoVideo
		} else if s.status != tiktokBrowserNoVideo {
			s.status = tiktokBrowserLoading
		}
	case state.Paused:
		s.noVideoAt = time.Time{}
		s.status = tiktokBrowserPaused
	default:
		s.noVideoAt = time.Time{}
		s.status = tiktokBrowserPlaying
	}
	advance := desired && state.HasVideo && !state.LoginWall && !state.Captcha &&
		(state.Ended || (state.Duration > 0 && state.Current >= state.Duration-0.35)) &&
		now.Sub(s.lastAdvance) > 2*time.Second
	if advance {
		s.lastAdvance = now
	}
	retryPlay := desired && state.HasVideo && state.Paused && !state.Ended &&
		!state.LoginWall && !state.Captcha && now.Sub(s.lastPlayTry) > 2*time.Second
	if retryPlay {
		s.lastPlayTry = now
	}
	s.mu.Unlock()

	if advance {
		s.next()
	} else if retryPlay {
		s.evalAsync(tiktokPlayJS)
	}
	if !desired && state.HasVideo && !state.Paused {
		s.evalAsync(tiktokPauseJS)
	}
}

// Page scripts. The "main" video is the one covering most of the
// viewport: TikTok keeps equally large neighbours mounted off screen.
const tiktokMainVideoJS = `
const vids=[...document.querySelectorAll('video')].filter(v=>v.getBoundingClientRect().width>0);
const seen=e=>{const r=e.getBoundingClientRect();return Math.max(0,Math.min(r.right,innerWidth)-Math.max(r.left,0))*Math.max(0,Math.min(r.bottom,innerHeight)-Math.max(r.top,0));};
vids.sort((a,b)=>seen(b)-seen(a));
const v=vids[0];`

const tiktokStateJS = `(()=>{` + tiktokMainVideoJS + `
const text=(document.body?document.body.innerText:'').slice(0,4000);
const captcha=!!document.querySelector('iframe[src*="captcha"]')||/verify to continue|drag the slider/i.test(text);
const loginWall=location.pathname.startsWith('/login')||!!document.querySelector('[data-e2e="login-modal"]');
const box=v?v.getBoundingClientRect():{left:0,top:0,width:0,height:0};
return JSON.stringify({
  rect:{x:box.left/innerWidth,y:box.top/innerHeight,w:box.width/innerWidth,h:box.height/innerHeight},
  hasVideo:!!v,
  paused:v?v.paused:true,
  ended:v?v.ended:false,
  current:v?v.currentTime:0,
  duration:v&&isFinite(v.duration)?v.duration:0,
  loginWall:loginWall,
  captcha:captcha
});})()`

const tiktokPlayJS = `(()=>{` + tiktokMainVideoJS + `
if(!v)return 'novideo';
v.muted=false;
const p=v.play();
if(p&&p.catch)p.catch(()=>{v.muted=true;v.play().catch(()=>{});});
return 'play';})()`

const tiktokPauseJS = `(()=>{document.querySelectorAll('video').forEach(v=>{try{v.pause()}catch(e){}});return 'paused';})()`

const tiktokNextJS = `(()=>{` + tiktokMainVideoJS + `
if(v&&v.ended)v.currentTime=0;
const ev=new KeyboardEvent('keydown',{key:'ArrowDown',code:'ArrowDown',keyCode:40,which:40,bubbles:true,cancelable:true});
(document.activeElement||document.body).dispatchEvent(ev);
document.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowDown',code:'ArrowDown',keyCode:40,which:40,bubbles:true,cancelable:true}));
window.scrollBy(0,window.innerHeight);
return 'next';})()`

const tiktokPrevJS = `(()=>{` + tiktokMainVideoJS + `
const ev=new KeyboardEvent('keydown',{key:'ArrowUp',code:'ArrowUp',keyCode:38,which:38,bubbles:true,cancelable:true});
(document.activeElement||document.body).dispatchEvent(ev);
document.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowUp',code:'ArrowUp',keyCode:38,which:38,bubbles:true,cancelable:true}));
window.scrollBy(0,-window.innerHeight);
return 'prev';})()`
