package tui

import (
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"sakura/internal/i18n"
	"sakura/internal/media"
	"sakura/internal/termimage"
)

// The side video of /tiktok: endless-runner gameplay next to the main one,
// for when a single video is not enough. It is an ordinary file from
// <config>/sakura/tiktok/subway/, looped; `/tiktok subway` fetches one the
// first time and shows or hides it after that. It lives and pauses with the
// main video and rides on its ticks.

// tiktokSubwayURL is a vertical clip from the Subway Surfers channel itself,
// titled "No Copyright".
const tiktokSubwayURL = "https://www.youtube.com/watch?v=QPW3XwBoQlw"

const tiktokSideGap = 2

type tiktokSide struct {
	tiktokPicture
	files       []string
	index       int
	offset      float64
	player      *tiktokPlayer
	hidden      bool
	downloading bool
}

func tiktokSideDir(tiktokDir string) string { return filepath.Join(tiktokDir, "subway") }

func (s *tiktokSide) load(files []string) {
	s.stop(false)
	s.files, s.index, s.lastFrame = files, 0, nil
}

func (s *tiktokSide) stop(saveOffset bool) {
	if s.player == nil {
		return
	}
	s.offset = 0
	if saveOffset {
		s.offset = s.player.elapsed()
	}
	s.player.stop()
	s.player = nil
}

// next moves on after a video ended, or drops one that never decoded.
func (s *tiktokSide) next(decoded bool) {
	s.stop(false)
	if !decoded {
		s.files = append(s.files[:s.index:s.index], s.files[s.index+1:]...)
		s.index--
	}
	if len(s.files) > 0 {
		s.index = (s.index + 1) % len(s.files)
	}
}

func (s *tiktokSide) advance() {
	if s.player == nil {
		return
	}
	frame, framesRead, finished := s.player.snapshot()
	if frame != nil {
		s.lastFrame, s.frameWidth, s.frameHeight = frame, s.player.width, s.player.height
	}
	if finished {
		s.next(framesRead > 0 || s.offset > 0)
	}
}

func tiktokSideDownloadArgs(url, dir string) []string {
	return []string{
		"--no-playlist",
		"--no-warnings",
		// Video only (it plays muted), no larger than the panel needs, and
		// H.264 when possible because it is the cheapest to decode.
		"-f", "bv*[height<=900][vcodec^=avc1]/bv*[height<=900]/b",
		"--max-filesize", "500M",
		"-o", filepath.Join(dir, "%(id)s.%(ext)s"),
		"--print", "after_move:filepath",
		"--", url,
	}
}

// handleTikTokSide is `/tiktok subway [url|file|folder]`.
func (m model) handleTikTokSide(args []string) (tea.Model, tea.Cmd) {
	st := m.tiktok()
	dir, err := tiktokDefaultDir()
	if err != nil {
		return m.appendSystemNotice(i18n.T("tui.tiktok.badPath", err.Error())), nil
	}
	dir = tiktokSideDir(dir)
	if st.side.downloading {
		return m.appendSystemNotice(i18n.T("tui.tiktok.subwayDownloading")), nil
	}
	if len(args) == 0 && st.enabled && !st.side.hidden && len(st.side.files) > 0 {
		st.side.hidden = true
		return m.appendSystemNotice(i18n.T("tui.tiktok.subwayOff")), nil
	}

	url := ""
	files := scanTikTokPlaylist(dir)
	if len(args) > 0 {
		files = nil
		if isTikTokURL(args[0]) {
			url = args[0]
		} else if files = resolveTikTokPath(args[0], m.cwd); len(files) == 0 {
			return m.appendSystemNotice(i18n.T("tui.tiktok.badPath", args[0])), nil
		}
	} else if len(files) == 0 {
		url = tiktokSubwayURL
	}

	var download tea.Cmd
	if url != "" {
		ytDlpPath, err := tiktokLookPath("yt-dlp")
		if err != nil {
			return m.appendSystemNotice(i18n.T("tui.tiktok.subwayNoYtDlp", dir)), nil
		}
		st.side.downloading = true
		download = m.startTikTokDownload(ytDlpPath, url, tiktokSideDownloadArgs(url, dir), true)
		m = m.appendSystemNotice(i18n.T("tui.tiktok.subwayDownloading"))
	} else {
		m = m.appendSystemNotice(i18n.T("tui.tiktok.subwayOn"))
	}
	st.side.hidden = false
	if st.enabled {
		if len(files) > 0 {
			st.side.load(files)
		}
		return m, download
	}
	next, cmd := m.handleTikTokCommand("")
	if len(files) > 0 {
		st.side.load(files)
	}
	return next, batchCommands(download, cmd)
}

// tiktokSideShown reports whether the panel has a side video and room for it.
func (m model) tiktokSideShown() bool {
	st := m.tiktokState
	cols, _ := m.tiktokPanelDims()
	return st != nil && !st.side.hidden && len(st.side.files) > 0 &&
		2+cols+tiktokSideGap+cols <= m.chatColumnWidth()
}

func (m model) syncTikTok() (model, tea.Cmd) {
	m, cmd := m.syncTikTokMain()
	return m.syncTikTokSide(), cmd
}

func (m model) syncTikTokSide() model {
	st := m.tiktokState
	if st == nil {
		return m
	}
	side := &st.side
	play := m.tiktokVisible() && !st.manualPaused && m.tiktokSideShown()
	width, height := m.tiktokFrameDims()
	if side.player != nil && (!play || side.player.width != width || side.player.height != height) {
		side.stop(true)
	}
	if !play || side.player != nil {
		return m
	}
	ffmpegPath, err := tiktokLookPath("ffmpeg")
	if err != nil {
		side.hidden = true
		return m.appendSystemNotice(i18n.T("tui.tiktok.noFFmpeg", media.FFmpegMissingHint(tuiFFmpegGOOS, tuiFFmpegGOARCH)))
	}
	player, err := tiktokStartPlayer(ffmpegPath, side.files[side.index], side.offset, width, height)
	if err != nil {
		side.next(false)
		return m
	}
	side.player = player
	return m
}

// tiktokImageDraws places both pictures on the blank rows tiktokPanelView
// leaves right above the composer. Either is nil when there is nothing to
// draw.
func (m model) tiktokImageDraws() (main, side *termimage.ImageDraw) {
	if !m.tiktokImageMode() || !m.tiktokVisible() {
		return nil, nil
	}
	st := m.tiktokState
	cols, rows := m.tiktokPanelDims()
	width, height := m.tiktokFrameDims()
	chat := m.chatColumnWidth()
	layout := m.scrollableTranscriptFrame(m.pinnedTitleBar(chat), m.footerView(chat))
	top := layout.composerRect.y - rows
	if layout.composerRect.height == 0 || top < layout.footerRect.y {
		return nil, nil // clipped by a short terminal
	}
	place := func(picture *tiktokPicture, id uint32, x int) *termimage.ImageDraw {
		if !picture.fits(width, height) {
			return nil
		}
		return &termimage.ImageDraw{
			ID: id, Animation: picture.animation(), State: termimage.Idle,
			X: x, Y: top, Columns: cols, Rows: rows, HeightPixels: height, Opaque: true,
		}
	}
	main = place(&st.tiktokPicture, tiktokImageID, 2)
	if m.tiktokSideShown() {
		side = place(&st.side.tiktokPicture, tiktokSideImageID, 2+cols+tiktokSideGap)
	}
	return main, side
}
