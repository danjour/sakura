package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"sakura/internal/termimage"
)

func sideTikTokModel(t *testing.T) (model, string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true})
	var played []string
	tiktokStartPlayer = func(_, path string, offset float64, width, height int) (*tiktokPlayer, error) {
		played = append(played, filepath.Base(path))
		return &tiktokPlayer{width: width, height: height, startOffset: offset}, nil
	}
	writeTikTokFiles(t, dir, "one.mp4", "subway/run.mp4")
	m := newModel(context.Background(), Options{AltScreen: true})
	m.altScreen, m.width, m.height = true, 120, 50
	return m, dir, &played
}

func TestTikTokSubwayPlaysBesideAndFollowsTheMainVideo(t *testing.T) {
	m, _, played := sideTikTokModel(t)
	next, _ := m.handleTikTokCommand("")
	m = next.(model)
	m.pending = true
	m, _ = m.syncTikTok()
	st := m.tiktokState
	if st.player == nil || st.side.player == nil {
		t.Fatalf("both videos should play, started %v", *played)
	}

	// It pauses with the main video and resumes where it stopped.
	st.side.player.framesRead = 24
	m.pendingPermission = &pendingPermissionPrompt{}
	m, _ = m.syncTikTok()
	if st.side.player != nil || st.side.offset != 2 {
		t.Fatalf("prompt: player=%v offset=%v", st.side.player, st.side.offset)
	}
	m.pendingPermission = nil
	m, _ = m.syncTikTok()
	if st.side.player == nil || st.side.player.startOffset != 2 {
		t.Fatal("should resume where it stopped")
	}

	// It loops when the clip ends.
	st.side.player.framesRead, st.side.player.finished = 10, true
	m, _ = m.handleTikTokTick(tiktokTickMsg{seq: st.tickSeq})
	m, _ = m.syncTikTok()
	if st.side.player == nil || st.side.player.startOffset != 0 {
		t.Fatal("should start over after the end")
	}

	// `/tiktok subway` hides only the second video.
	next, _ = m.handleTikTokCommand("subway")
	m, _ = next.(model).syncTikTok()
	if st.side.player != nil || st.player == nil {
		t.Fatal("/tiktok subway should hide the side video and keep the main one")
	}
	next, _ = m.handleTikTokCommand("subway")
	m, _ = next.(model).syncTikTok()
	if st.side.player == nil {
		t.Fatal("/tiktok subway should bring it back")
	}

	// No room for two: the main video stays.
	m.width = 50
	m, _ = m.syncTikTok()
	if st.side.player != nil || st.player == nil {
		t.Fatal("narrow terminal should drop only the side video")
	}

	m.width = 120
	m, _ = m.syncTikTok()
	m.shutdownTikTok()
	if st.side.player != nil {
		t.Fatal("quitting must stop the side video too")
	}
}

func TestTikTokSubwayIsDrawnToTheRight(t *testing.T) {
	m, _, _ := sideTikTokModel(t)
	next, _ := m.handleTikTokCommand("")
	m = next.(model)
	m.pending = true
	m, _ = m.syncTikTok()
	st := m.tiktokState
	width, height := m.tiktokFrameDims()
	st.lastFrame, st.frameWidth, st.frameHeight = make([]byte, width*height*3), width, height
	st.side.lastFrame, st.side.frameWidth, st.side.frameHeight = make([]byte, width*height*3), width, height

	// Half-blocks: every row holds both videos.
	cols, rows := m.tiktokPanelDims()
	lines := strings.Split(m.tiktokPanelView(120), "\n")
	if len(lines) != rows+1 {
		t.Fatalf("panel rows = %d, want %d", len(lines), rows+1)
	}
	for _, line := range lines[1:] {
		if got := strings.Count(stripANSI(line), "▀"); got != cols*2 {
			t.Fatalf("row has %d cells of video, want %d", got, cols*2)
		}
	}

	// Real images: same row, no overlap.
	m.tiktokRenderer = termimage.NewImageRenderer(termimage.ImageSupport{Protocol: termimage.ImageProtocolSixel})
	width, height = m.tiktokFrameDims()
	st.lastFrame, st.frameWidth, st.frameHeight = make([]byte, width*height*3), width, height
	st.side.lastFrame, st.side.frameWidth, st.side.frameHeight = make([]byte, width*height*3), width, height
	left, right := m.tiktokImageDraws()
	if left == nil || right == nil {
		t.Fatal("both images should be drawn")
	}
	if left.Y != right.Y || right.X < left.X+left.Columns || left.ID == right.ID {
		t.Fatalf("left=%+v right=%+v", left, right)
	}
}

func TestTikTokSubwayDownloadsOnce(t *testing.T) {
	m, dir, _ := sideTikTokModel(t)
	clip := filepath.Join(dir, "subway", "run.mp4")
	if err := os.Remove(clip); err != nil {
		t.Fatal(err)
	}

	next, cmd := m.handleTikTokCommand("subway")
	m = next.(model)
	if cmd != nil || !strings.Contains(lastTranscriptText(m), filepath.Join(dir, "subway")) {
		t.Fatalf("without yt-dlp the notice should name the folder: %q", lastTranscriptText(m))
	}

	stubTikTokEnv(t, dir, map[string]bool{"ffmpeg": true, "yt-dlp": true})
	next, cmd = m.handleTikTokCommand("subway")
	m = next.(model)
	if cmd == nil || !m.tiktokState.side.downloading {
		t.Fatal("first use should download the clip")
	}
	stops := len(m.tiktokState.downloadStop)
	next, _ = m.handleTikTokCommand("subway")
	m = next.(model)
	if len(m.tiktokState.downloadStop) != stops {
		t.Fatal("a second call must not start another download")
	}

	playlist := len(m.tiktokState.playlist)
	m, _ = m.handleTikTokDownload(tiktokDownloadMsg{path: clip, side: true})
	st := m.tiktokState
	if st.side.downloading || len(st.side.files) != 1 || len(st.playlist) != playlist {
		t.Fatalf("side=%+v playlist=%v", st.side.files, st.playlist)
	}
	m.shutdownTikTok()

	args := strings.Join(tiktokSideDownloadArgs(tiktokSubwayURL, "/subway"), " ")
	if !strings.HasSuffix(args, "-- "+tiktokSubwayURL) || strings.Contains(args, "cookies") {
		t.Fatalf("args = %s", args)
	}
}

func TestTikTokDownloadRetriesOnlyForbidden(t *testing.T) {
	old := tiktokRunYtDlp
	t.Cleanup(func() { tiktokRunYtDlp = old })
	for _, tc := range []struct {
		stderr    string
		failures  int
		wantRuns  int
		wantError string
	}{
		{"ERROR: HTTP Error 403: Forbidden\n", 1, 2, ""},
		{"ERROR: HTTP Error 403: Forbidden\n", 9, 3, "ERROR: HTTP Error 403: Forbidden"},
		{"warning\nERROR: login required\n", 9, 1, "ERROR: login required"},
	} {
		runs := 0
		tiktokRunYtDlp = func(context.Context, string, []string) ([]byte, error) {
			runs++
			if runs <= tc.failures {
				return nil, &exec.ExitError{Stderr: []byte(tc.stderr)}
			}
			return []byte("clip.mp4"), nil
		}
		_, err := tiktokDownload(context.Background(), "yt-dlp", nil)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if runs != tc.wantRuns || got != tc.wantError {
			t.Errorf("%q: runs=%d err=%q, want %d %q", tc.stderr, runs, got, tc.wantRuns, tc.wantError)
		}
	}
}
