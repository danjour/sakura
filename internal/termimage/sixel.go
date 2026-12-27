package termimage

import (
	"bytes"
	"fmt"
	"image"
	"strconv"

	xdraw "golang.org/x/image/draw"
)

const (
	sixelBandHeight = 6
	sixelMaxColors  = 255 // terminals offer 256 registers
	sixelBins       = 1 << 15
)

// sixelBin gathers the pixels whose channels share their top five bits.
type sixelBin struct {
	key              int
	count            int
	red, green, blue int
}

func sixelBinKey(red, green, blue uint8) int {
	return int(red>>3)<<10 | int(green>>3)<<5 | int(blue>>3)
}

// sixelPalette picks the colors that suit this image best by median cut and
// returns them with the palette index of every bin. A fixed palette would
// need dithering, which reads as noise once the terminal rescales it.
func sixelPalette(bins []sixelBin) (palette [][3]int, index []uint8) {
	type box struct {
		bins          []sixelBin
		count         int
		shift, spread int // widest channel, as a shift into the bin key
	}
	measure := func(bins []sixelBin) box {
		out := box{bins: bins}
		low, high := [3]int{31, 31, 31}, [3]int{}
		for _, bin := range bins {
			out.count += bin.count
			for channel := range 3 {
				value := bin.key >> (channel * 5) & 31
				low[channel], high[channel] = min(low[channel], value), max(high[channel], value)
			}
		}
		for channel := range 3 {
			if spread := high[channel] - low[channel]; spread > out.spread {
				out.shift, out.spread = channel*5, spread
			}
		}
		return out
	}

	boxes := []box{measure(bins)}
	for len(boxes) < sixelMaxColors {
		widest := 0
		for i, candidate := range boxes {
			if candidate.count*candidate.spread > boxes[widest].count*boxes[widest].spread {
				widest = i
			}
		}
		target := boxes[widest]
		if target.spread == 0 {
			break // every color already has its own entry
		}
		var histogram [32]int
		lowest, highest := 31, 0
		for _, bin := range target.bins {
			value := bin.key >> target.shift & 31
			histogram[value] += bin.count
			lowest, highest = min(lowest, value), max(highest, value)
		}
		cut, below := lowest, histogram[lowest]
		for cut+1 < highest && below*2 < target.count {
			cut++
			below += histogram[cut]
		}
		split := 0
		for i, bin := range target.bins {
			if bin.key>>target.shift&31 <= cut {
				target.bins[i], target.bins[split] = target.bins[split], target.bins[i]
				split++
			}
		}
		boxes[widest] = measure(target.bins[:split])
		boxes = append(boxes, measure(target.bins[split:]))
	}

	index = make([]uint8, sixelBins)
	for i, box := range boxes {
		var red, green, blue int
		for _, bin := range box.bins {
			red, green, blue = red+bin.red, green+bin.green, blue+bin.blue
			index[bin.key] = uint8(i)
		}
		total := max(1, box.count)
		palette = append(palette, [3]int{red / total, green / total, blue / total})
	}
	return palette, index
}

func encodeSixel(source image.Image) ([]byte, error) {
	if source == nil || source.Bounds().Empty() {
		return nil, fmt.Errorf("sixel image dimensions must be non-zero")
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	pixels, ok := source.(*image.NRGBA)
	if !ok {
		pixels = image.NewNRGBA(image.Rect(0, 0, width, height))
		xdraw.Draw(pixels, pixels.Bounds(), source, bounds.Min, xdraw.Src)
	}
	rowAt := func(y int) []uint8 {
		return pixels.Pix[pixels.PixOffset(pixels.Rect.Min.X, pixels.Rect.Min.Y+y):][:width*4]
	}

	all := make([]sixelBin, sixelBins)
	for y := range height {
		row := rowAt(y)
		for x := 0; x < len(row); x += 4 {
			if row[x+3] < 128 {
				continue
			}
			bin := &all[sixelBinKey(row[x], row[x+1], row[x+2])]
			bin.count++
			bin.red += int(row[x])
			bin.green += int(row[x+1])
			bin.blue += int(row[x+2])
		}
	}
	bins := make([]sixelBin, 0, 4096)
	for key, bin := range all {
		if bin.count > 0 {
			bin.key = key
			bins = append(bins, bin)
		}
	}
	palette, index := sixelPalette(bins)

	var output bytes.Buffer
	output.Grow(width * height)
	fmt.Fprintf(&output, "\x1bP9;1;0q\"1;1;%d;%d", width, height)
	for i, color := range palette {
		fmt.Fprintf(&output, "#%d;2;%d;%d;%d", i, (color[0]*100+127)/255, (color[1]*100+127)/255, (color[2]*100+127)/255)
	}

	masks := make([]byte, len(palette)*width) // six-pixel columns, one row per color
	for bandTop := 0; bandTop < height; bandTop += sixelBandHeight {
		if bandTop > 0 {
			output.WriteByte('-')
		}
		clear(masks)
		var used [sixelMaxColors]bool
		for y := bandTop; y < min(height, bandTop+sixelBandHeight); y++ {
			row := rowAt(y)
			for x := range width {
				pixel := row[x*4 : x*4+4]
				if pixel[3] < 128 {
					continue
				}
				color := int(index[sixelBinKey(pixel[0], pixel[1], pixel[2])])
				used[color] = true
				masks[color*width+x] |= 1 << (y - bandTop)
			}
		}
		first := true
		for color, present := range used {
			if !present {
				continue
			}
			if !first {
				output.WriteByte('$')
			}
			first = false
			output.WriteByte('#')
			output.WriteString(strconv.Itoa(color))
			writeSixelRuns(&output, masks[color*width:(color+1)*width])
		}
	}
	output.WriteString("\x1b\\")
	return output.Bytes(), nil
}

// writeSixelRuns run-length encodes one color of one band. Most of it is
// empty, so this is what keeps a video frame small enough to stream.
func writeSixelRuns(output *bytes.Buffer, masks []byte) {
	for start := 0; start < len(masks); {
		end := start + 1
		for end < len(masks) && masks[end] == masks[start] {
			end++
		}
		run, char := end-start, '?'+masks[start]
		switch {
		case end == len(masks) && masks[start] == 0: // trailing blanks draw nothing
		case run > 3:
			output.WriteByte('!')
			output.WriteString(strconv.Itoa(run))
			output.WriteByte(char)
		default:
			for range run {
				output.WriteByte(char)
			}
		}
		start = end
	}
}
