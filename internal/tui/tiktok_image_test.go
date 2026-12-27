package tui

import (
	"context"
	"image"
	"image/color"
	"strings"
	"testing"

	"sakura/internal/termimage"
)

func TestTikTokImageSitsRightAboveComposer(t *testing.T) {
	m := newModel(context.Background(), Options{AltScreen: true})
	m.altScreen, m.width, m.height, m.pending = true, 100, 50, true
	m.tiktok().enabled = true
	m.tiktok().playlist = []string{"/v/a.mp4"}
	m.tiktokRenderer = termimage.NewImageRenderer(termimage.ImageSupport{Protocol: termimage.ImageProtocolSixel})
	if firstTikTokDraw(m) != nil {
		t.Fatal("nothing to draw before the first frame")
	}
	st := m.tiktokState
	st.frameWidth, st.frameHeight = m.tiktokFrameDims()
	st.lastFrame = make([]byte, st.frameWidth*st.frameHeight*3)

	cols, rows := m.tiktokPanelDims()
	if st.frameWidth != cols*10 || st.frameHeight != rows*20 {
		t.Fatalf("frame = %dx%d for %dx%d cells", st.frameWidth, st.frameHeight, cols, rows)
	}
	draw := firstTikTokDraw(m)
	if draw == nil {
		t.Fatal("frame not drawn")
	}
	screen := strings.Split(m.transcriptView(), "\n")
	if !strings.Contains(screen[draw.Y-1], "tiktok") {
		t.Fatalf("row above the image = %q, want the panel title", screen[draw.Y-1])
	}
	for y := draw.Y; y < draw.Y+draw.Rows; y++ {
		if strings.TrimSpace(stripANSI(screen[y])) != "" {
			t.Fatalf("image row %d covers text: %q", y, screen[y])
		}
	}
	if strings.TrimSpace(stripANSI(screen[draw.Y+draw.Rows])) == "" {
		t.Fatal("composer should start right below the image")
	}
	if again := firstTikTokDraw(m); again.Animation != draw.Animation {
		t.Fatal("an unchanged frame must not be encoded twice")
	}
	m.pending = false
	if firstTikTokDraw(m) != nil {
		t.Fatal("hidden panel must drop its image")
	}
}

func TestTikTokRendererOnlyWhereVideoWorks(t *testing.T) {
	env := func(wt string) func(string) string {
		return func(name string) string {
			if name == "WT_SESSION" {
				return wt
			}
			return ""
		}
	}
	for _, tc := range []struct {
		protocol termimage.ImageProtocol
		wt       string
		want     bool
	}{
		{termimage.ImageProtocolSixel, "id", true},
		{termimage.ImageProtocolSixel, "", false},
		{termimage.ImageProtocolKitty, "", true},
		{termimage.ImageProtocolKittyLocalFile, "", false},
		{termimage.ImageProtocolNone, "", false},
	} {
		got := newTikTokRenderer(termimage.ImageSupport{Protocol: tc.protocol}, env(tc.wt)) != nil
		if got != tc.want {
			t.Errorf("protocol %d, WT %q: renderer = %t, want %t", tc.protocol, tc.wt, got, tc.want)
		}
	}
}

func TestTikTokCropLeavesSidebarOut(t *testing.T) {
	page := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := range 100 {
		for x := range 100 {
			shade := color.NRGBA{R: 255, A: 255} // sidebar
			if x >= 20 {
				shade = color.NRGBA{G: 255, A: 255}
			}
			page.SetNRGBA(x, y, shade)
		}
	}
	rect, ok := tiktokRect{X: 0.2, Y: -0.1, W: 0.8, H: 1.2}.onScreen()
	if !ok {
		t.Fatal("mostly visible video rejected")
	}
	frame := tiktokFrameToRGB(cropTikTokPage(page, rect), 9, 16)
	for i := 0; i < len(frame); i += 3 {
		if frame[i] != 0 || frame[i+1] != 255 {
			t.Fatalf("pixel %d = %v, sidebar leaked in", i/3, frame[i:i+3])
		}
	}
	if _, ok := (tiktokRect{Y: 0.7, W: 1, H: 1}).onScreen(); ok {
		t.Fatal("mid-scroll video must not move the crop")
	}
	if got := cropTikTokPage(page, tiktokRect{}); got != image.Image(page) {
		t.Fatal("no video rect should keep the whole page")
	}
}

func firstTikTokDraw(m model) *termimage.ImageDraw {
	draw, _ := m.tiktokImageDraws()
	return draw
}
