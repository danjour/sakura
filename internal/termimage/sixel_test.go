package termimage

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

// decodeSixel is the terminal's side of encodeSixel, for round trips.
func decodeSixel(t *testing.T, data string, width, height int) *image.NRGBA {
	t.Helper()
	data, ok := strings.CutPrefix(data, "\x1bP9;1;0q")
	if !ok || !strings.HasSuffix(data, "\x1b\\") {
		t.Fatal("not a sixel sequence")
	}
	data = strings.TrimSuffix(data, "\x1b\\")
	out := image.NewNRGBA(image.Rect(0, 0, width, height))
	palette := map[int]color.NRGBA{}
	numbers := func(i int) ([]int, int) {
		values := []int{0}
		for ; i < len(data); i++ {
			if data[i] == ';' {
				values = append(values, 0)
			} else if data[i] >= '0' && data[i] <= '9' {
				values[len(values)-1] = values[len(values)-1]*10 + int(data[i]-'0')
			} else {
				break
			}
		}
		return values, i
	}
	x, band, current, repeat := 0, 0, color.NRGBA{}, 1
	for i := 0; i < len(data); {
		char := data[i]
		i++
		var args []int
		switch char {
		case '"':
			_, i = numbers(i)
		case '#':
			args, i = numbers(i)
			if len(args) == 5 {
				palette[args[0]] = color.NRGBA{uint8(args[2] * 255 / 100), uint8(args[3] * 255 / 100), uint8(args[4] * 255 / 100), 255}
			}
			current = palette[args[0]]
		case '!':
			args, i = numbers(i)
			repeat = args[0]
		case '$':
			x = 0
		case '-':
			x, band = 0, band+1
		default:
			for ; repeat > 0; repeat-- {
				for bit := range 6 {
					if (char-'?')>>bit&1 == 1 {
						if !(image.Pt(x, band*6+bit).In(out.Rect)) {
							t.Fatalf("pixel (%d,%d) outside the image", x, band*6+bit)
						}
						out.SetNRGBA(x, band*6+bit, current)
					}
				}
				x++
			}
			repeat = 1
		}
	}
	return out
}

func TestEncodeSixelRoundTrip(t *testing.T) {
	const width, height = 64, 50 // not a multiple of the band height
	source := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			source.SetNRGBA(x, y, color.NRGBA{uint8(x * 4), uint8(y * 5), 128, 255})
		}
	}
	source.SetNRGBA(3, 3, color.NRGBA{}) // transparent
	encoded, err := encodeSixel(source)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeSixel(t, string(encoded), width, height)
	if got.NRGBAAt(3, 3).A != 0 {
		t.Fatal("transparent pixel was painted")
	}
	// 255 colors cannot match every pixel, but no area may drift.
	for blockY := 8; blockY+8 <= height; blockY += 8 {
		for blockX := 8; blockX+8 <= width; blockX += 8 {
			var want, have [3]int
			for y := blockY; y < blockY+8; y++ {
				for x := blockX; x < blockX+8; x++ {
					a, b := source.NRGBAAt(x, y), got.NRGBAAt(x, y)
					if b.A != 255 {
						t.Fatalf("pixel (%d,%d) missing", x, y)
					}
					for c, pair := range [3][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}} {
						want[c] += int(pair[0])
						have[c] += int(pair[1])
					}
				}
			}
			for c := range 3 {
				if diff := (want[c] - have[c]) / 64; diff > 8 || diff < -8 {
					t.Fatalf("block (%d,%d) channel %d is off by %d", blockX, blockY, c, diff)
				}
			}
		}
	}
}

func TestOpaqueFrameReplacesWithoutErasing(t *testing.T) {
	frame := func(shade uint8) *Animation {
		picture := image.NewNRGBA(image.Rect(0, 0, 20, 40))
		for i := range picture.Pix {
			picture.Pix[i] = shade | 0x80
		}
		animation, err := ThumbnailAnimation(picture)
		if err != nil {
			t.Fatal(err)
		}
		return animation
	}
	renderer := NewImageRenderer(ImageSupport{Protocol: ImageProtocolSixel})
	draw := ImageDraw{ID: 1, Animation: frame(1), State: Idle, Columns: 2, Rows: 2, HeightPixels: 40, Opaque: true}
	render := func() (erase, update string) {
		var eraseBuf, updateBuf strings.Builder
		renderer.Set(&draw)
		if err := renderer.RenderFrame(&eraseBuf, &updateBuf); err != nil {
			t.Fatal(err)
		}
		return eraseBuf.String(), updateBuf.String()
	}
	render()
	draw.Animation = frame(2)
	if erase, update := render(); erase != "" || !strings.Contains(update, "\x1bP") {
		t.Fatalf("next frame in place: erase=%q, drawn=%t", erase, update != "")
	}
	draw.Y, draw.Animation = 5, frame(3)
	if erase, _ := render(); erase == "" {
		t.Fatal("moving the image must erase the old place")
	}
}

func BenchmarkEncodeSixelVideoFrame(b *testing.B) {
	source := image.NewNRGBA(image.Rect(0, 0, 270, 480))
	for i := range source.Pix {
		source.Pix[i] = uint8(i*7 + i/1080*3)
		if i%4 == 3 {
			source.Pix[i] = 255
		}
	}
	for b.Loop() {
		data, err := encodeSixel(source)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(len(data))/1024, "KiB/frame")
	}
}
