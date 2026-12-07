package sixel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

const maxColors = 256

// Encoder writes still images as DEC Sixel device control strings.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo:           (Decoder{}).FormatInfo(),
		SupportsTransparency: true,
		MaxBitDepth:          7, // RGB components are encoded as percentages (0–100).
	}
}

// Encode writes one Sixel image and leaves w open. Alpha below 128 is
// transparent. Images with more than 256 colors are quantized.
func Encode(w io.Writer, img image.Image) error {
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "sixel", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: Sixel does not accept format options", picsetgo.ErrInvalidEncodeOptions)
	}
	if w == nil || img == nil {
		return errors.New("Sixel requires a writer and image")
	}

	ctx := context.Background()
	src, err := rasterconvert.New(ctx, img.Image, imagelimit.MaxPixels, imagelimit.MaxPixels)
	if err != nil {
		return err
	}
	palette, err := selectPalette(ctx, src.Image)
	if err != nil {
		return err
	}
	width, height := src.Width, src.Height
	n, err := imagelimit.Bytes(width, len(palette.colors))
	if err != nil {
		return err
	}
	bands := make([]byte, n)
	ends := make([]int, len(palette.colors))
	buf := bufio.NewWriter(w)
	// P2=1 retains the background for bit positions left unset.
	fmt.Fprintf(buf, "\x1bP0;1;0q\"1;1;%d;%d", width, height)
	for i, c := range palette.colors {
		fmt.Fprintf(buf, "#%d;2;%d;%d;%d", i, percent(c.R), percent(c.G), percent(c.B))
	}
	columns := 0
	for y := 0; y < height; y += 6 {
		if y != 0 {
			buf.WriteByte('-')
		}
		clear(bands)
		clear(ends)
		for dy := 0; dy < min(6, height-y); dy++ {
			for x := 0; x < width; x++ {
				c := sampleColor(src.Image, src.Bounds.Min.X+x, src.Bounds.Min.Y+y+dy)
				if c.A == 0 {
					continue
				}
				i := palette.index(c)
				bands[i*width+x] |= 1 << dy
				ends[i] = max(ends[i], x+1)
			}
		}
		hasColor := false
		for i, end := range ends {
			if end == 0 {
				continue
			}
			if end > imagelimit.MaxPixels-columns {
				return fmt.Errorf("Sixel bands exceed column limit %d", imagelimit.MaxPixels)
			}
			columns += end
			if hasColor {
				buf.WriteByte('$')
			}
			hasColor = true
			fmt.Fprintf(buf, "#%d", i)
			writeBand(buf, bands[i*width:i*width+end])
		}
		if !hasColor {
			if columns == imagelimit.MaxPixels {
				return fmt.Errorf("Sixel bands exceed column limit %d", imagelimit.MaxPixels)
			}
			buf.WriteByte('?')
			columns++
		}
	}
	buf.WriteString("\x1b\\")
	// A buffered write error is sticky and is also returned by Flush.
	return buf.Flush()
}

func writeBand(w *bufio.Writer, masks []byte) {
	for start := 0; start < len(masks); {
		end := start + 1
		for end < len(masks) && masks[end] == masks[start] && end-start < 255 {
			end++
		}
		pixel := masks[start] + '?'
		if end-start >= 4 {
			fmt.Fprintf(w, "!%d%c", end-start, pixel)
		} else {
			for range end - start {
				w.WriteByte(pixel)
			}
		}
		start = end
	}
}

func percent(v uint8) int { return (int(v)*100 + 127) / 255 }

func sampleColor(img image.Image, x, y int) color.NRGBA {
	c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	if c.A < 128 {
		return color.NRGBA{}
	}
	c.A = 255
	return c
}

func representableColor(c color.NRGBA) color.NRGBA {
	// Use the RGB values that will actually be transmitted to the terminal.
	c.R = uint8((percent(c.R)*255 + 50) / 100)
	c.G = uint8((percent(c.G)*255 + 50) / 100)
	c.B = uint8((percent(c.B)*255 + 50) / 100)
	return c
}

type sixelPalette struct {
	colors  []color.NRGBA
	exact   map[color.NRGBA]int
	nearest color.Palette
	cache   []uint16
}

func selectPalette(ctx context.Context, img image.Image) (sixelPalette, error) {
	p := sixelPalette{exact: make(map[color.NRGBA]int)}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := representableColor(sampleColor(img, x, y))
			if c.A == 0 {
				continue
			}
			if _, ok := p.exact[c]; ok {
				continue
			}
			if len(p.colors) == maxColors {
				return quantizePalette(ctx, img)
			}
			p.exact[c] = len(p.colors)
			p.colors = append(p.colors, c)
		}
	}
	return p, nil
}

func quantizePalette(ctx context.Context, img image.Image) (sixelPalette, error) {
	b := img.Bounds()
	// Sample at most 128 by 128 pixels for a bounded median cut, even
	// when Encode is used for exporting a full-size image.
	const sampleAxis = 128
	w, h := min(b.Dx(), sampleAxis), min(b.Dy(), sampleAxis)
	sample := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := b.Min.Y + int(int64(2*y+1)*int64(b.Dy())/int64(2*h))
		for x := 0; x < w; x++ {
			sx := b.Min.X + int(int64(2*x+1)*int64(b.Dx())/int64(2*w))
			sample.SetNRGBA(x, y, sampleColor(img, sx, sy))
		}
	}
	src, err := rasterconvert.New(ctx, sample, sampleAxis*sampleAxis, sampleAxis)
	if err != nil {
		return sixelPalette{}, err
	}
	colors, _, err := rasterconvert.MedianCut(ctx, src, maxColors, false)
	if err != nil {
		return sixelPalette{}, err
	}
	p := sixelPalette{colors: colors, nearest: make(color.Palette, len(colors)), cache: make([]uint16, 1<<15)}
	for i, c := range colors {
		p.colors[i] = representableColor(c)
		p.nearest[i] = p.colors[i]
	}
	return p, nil
}

func (p *sixelPalette) index(c color.NRGBA) int {
	if p.exact != nil {
		return p.exact[representableColor(c)]
	}
	// Resolve each 5-bit RGB bin only once per image.
	r, g, b := int(c.R)>>3, int(c.G)>>3, int(c.B)>>3
	key := r<<10 | g<<5 | b
	if p.cache[key] == 0 {
		mid := color.NRGBA{R: uint8(r*8 + 4), G: uint8(g*8 + 4), B: uint8(b*8 + 4), A: 255}
		p.cache[key] = uint16(p.nearest.Index(mid) + 1)
	}
	return int(p.cache[key]) - 1
}
