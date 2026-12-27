package tui

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// tiktokFPS is the decode/render rate for the meme panel. Modest on
// purpose: it is a background distraction, not a video player.
const tiktokFPS = 12

// tiktokPlayer owns one ffmpeg child decoding a single video into raw
// RGB24 frames paced at tiktokFPS. Pausing is implemented by stopping
// the process and remembering the offset; resuming starts a fresh
// ffmpeg with -ss. That keeps exactly one child process alive while
// playing and none while paused, hidden, or idle.
type tiktokPlayer struct {
	mu          sync.Mutex
	cmd         *exec.Cmd
	cancel      context.CancelFunc
	done        chan struct{}
	frame       []byte
	framesRead  int
	startOffset float64
	width       int // pixels (== terminal columns)
	height      int // pixels (== terminal rows * 2)
	finished    bool
	err         error
}

func tiktokFFmpegArgs(path string, offset float64, width, height int) []string {
	// Scale to fill the portrait panel, center-cropping landscape
	// sources the way TikTok itself would.
	filter := fmt.Sprintf("fps=%d,scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d",
		tiktokFPS, width, height, width, height)
	args := []string{"-hide_banner", "-loglevel", "error"}
	if offset > 0.05 {
		args = append(args, "-ss", strconv.FormatFloat(offset, 'f', 3, 64))
	}
	return append(args,
		"-i", path,
		"-an", // no audio in this version, by design
		"-vf", filter,
		"-f", "rawvideo", "-pix_fmt", "rgb24", "-",
	)
}

func startTikTokPlayer(ffmpegPath, path string, offset float64, width, height int) (*tiktokPlayer, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, ffmpegPath, tiktokFFmpegArgs(path, offset, width, height)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	// stderr goes nowhere: decode errors surface as a short/empty
	// stream, which the caller treats as "skip this video".
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	p := &tiktokPlayer{
		cmd:         cmd,
		cancel:      cancel,
		done:        make(chan struct{}),
		startOffset: offset,
		width:       width,
		height:      height,
	}
	go p.pump(ctx, stdout)
	return p, nil
}

// pump reads frames and paces them at tiktokFPS. ffmpeg decodes as
// fast as the pipe drains, so without pacing a 15s clip would flash
// by in a second; the sleep also back-pressures ffmpeg through the
// pipe buffer instead of buffering the whole video in memory.
func (p *tiktokPlayer) pump(ctx context.Context, stdout io.Reader) {
	defer close(p.done)
	frameSize := p.width * p.height * 3
	buf := make([]byte, frameSize)
	start := time.Now()
	for {
		if _, err := io.ReadFull(stdout, buf); err != nil {
			p.mu.Lock()
			p.finished = true
			if err != io.EOF && err != io.ErrUnexpectedEOF {
				p.err = err
			}
			p.mu.Unlock()
			break
		}
		frame := make([]byte, frameSize)
		copy(frame, buf)
		p.mu.Lock()
		p.frame = frame
		p.framesRead++
		n := p.framesRead
		p.mu.Unlock()

		deadline := start.Add(time.Duration(float64(n) / tiktokFPS * float64(time.Second)))
		wait := time.Until(deadline)
		if wait <= 0 {
			continue
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			// Mark finished so a waiter never hangs on a stopped player.
			p.mu.Lock()
			p.finished = true
			p.mu.Unlock()
			_ = p.cmd.Wait()
			return
		case <-timer.C:
		}
	}
	_ = p.cmd.Wait()
}

// stop kills the ffmpeg child and waits for it to be reaped.
func (p *tiktokPlayer) stop() {
	if p == nil || p.cancel == nil {
		return
	}
	p.cancel()
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		if p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		<-p.done
	}
}

// elapsed is the playback position in seconds, for pause/resume.
func (p *tiktokPlayer) elapsed() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.startOffset + float64(p.framesRead)/tiktokFPS
}

func (p *tiktokPlayer) snapshot() (frame []byte, framesRead int, finished bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.frame, p.framesRead, p.finished
}

// renderTikTokFrame renders one RGB24 frame (width x height pixels,
// height even) as half-block cells: foreground = top pixel,
// background = bottom pixel, glyph '▀'. Truecolor ANSI works in
// Windows Terminal, kitty, WezTerm, iTerm2 and plain xterm, so no
// kitty/sixel graphics protocol (and no image cleanup) is needed.
func renderTikTokFrame(frame []byte, width, height int, noColor bool) string {
	if width <= 0 || height < 2 || len(frame) < width*height*3 {
		return ""
	}
	var b strings.Builder
	for row := 0; row < height/2; row++ {
		if row > 0 {
			b.WriteByte('\n')
		}
		if noColor {
			for col := 0; col < width; col++ {
				top := pixelLuminance(frame, width, col, row*2)
				bottom := pixelLuminance(frame, width, col, row*2+1)
				b.WriteRune(shadeRune((top + bottom) / 2))
			}
			continue
		}
		var lastTop, lastBottom [3]byte
		for col := 0; col < width; col++ {
			top := pixelAt(frame, width, col, row*2)
			bottom := pixelAt(frame, width, col, row*2+1)
			if col == 0 || top != lastTop || bottom != lastBottom {
				fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm",
					top[0], top[1], top[2], bottom[0], bottom[1], bottom[2])
				lastTop, lastBottom = top, bottom
			}
			b.WriteRune('▀')
		}
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

func pixelAt(frame []byte, width, x, y int) [3]byte {
	i := (y*width + x) * 3
	return [3]byte{frame[i], frame[i+1], frame[i+2]}
}

func pixelLuminance(frame []byte, width, x, y int) int {
	p := pixelAt(frame, width, x, y)
	return (int(p[0])*299 + int(p[1])*587 + int(p[2])*114) / 1000
}

func shadeRune(luminance int) rune {
	const shades = " .:-=+*#%@"
	idx := luminance * (len(shades) - 1) / 255
	if idx < 0 {
		idx = 0
	}
	if idx >= len(shades) {
		idx = len(shades) - 1
	}
	return rune(shades[idx])
}
