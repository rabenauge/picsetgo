package picsetgo

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"io"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/rabenauge/picsetgo/internal/framearea"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

type gifEncoder struct{}

func (gifEncoder) FormatInfo() ExportFormatInfo {
	return ExportFormatInfo{
		FormatInfo:        FormatInfo{Format: "gif", Description: "Graphics Interchange Format", Extensions: []string{".gif"}, MimeTypes: []string{"image/gif"}},
		SupportsAnimation: true, SupportsTransparency: true, MaxBitDepth: 8,
	}
}

func (gifEncoder) Encode(w io.Writer, img *Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: GIF does not accept format options", ErrInvalidEncodeOptions)
	}
	if len(img.Frames) == 0 {
		p, err := palettedForGIF(img.Image)
		if err != nil {
			return err
		}
		return gif.Encode(w, p, nil)
	}

	g := &gif.GIF{
		Image: make([]*image.Paletted, 0, len(img.Frames)),
		Delay: make([]int, 0, len(img.Frames)),
	}
	// A decoded animation can have a logical screen larger than its first frame.
	// Preserve that canvas when the decoder provides its dimensions.
	if width, ok := img.Meta["width"].(int); ok && width > 0 {
		if height, ok := img.Meta["height"].(int); ok && height > 0 {
			g.Config.Width = width
			g.Config.Height = height
		}
	}
	if plays, ok := img.Meta["plays"].(uint32); ok {
		if plays > math.MaxUint16+1 {
			return errors.New("play count exceeds GIF maximum")
		}
		if plays == 1 {
			g.LoopCount = -1
		} else if plays > 1 {
			g.LoopCount = int(plays) - 1
		}
	}
	var disposal []int
	if img.Format == "gif" {
		// GIF frames retain their original offsets and transparent pixels.
		// Their playback requires the original disposal and background too.
		disposal, _ = img.Meta["disposal"].([]int)
		if loops, ok := img.Meta["loopCount"].(int); ok {
			g.LoopCount = loops
		}
		if palette, ok := img.Meta["globalPalette"].(color.Palette); ok {
			g.Config.ColorModel = palette
		}
		if background, ok := img.Meta["backgroundIndex"].(int); ok && background >= 0 && background < 256 {
			g.BackgroundIndex = byte(background)
		}
	}
	for i, frame := range img.Frames {
		if frame.Image == nil {
			continue
		}
		delay := frame.Delay
		if delay > math.MaxUint16 {
			return fmt.Errorf("frame %d delay of %d centiseconds exceeds GIF maximum of %d", i, delay, math.MaxUint16)
		}
		// In ANI, zero is an explicit step duration in the source timeline.
		if delay < 0 || (delay == 0 && img.Format != "ani") {
			delay = 10
		}
		pixels, err := palettedForGIF(frame.Image)
		if err != nil {
			return fmt.Errorf("frame %d: %w", i, err)
		}
		g.Image = append(g.Image, pixels)
		g.Delay = append(g.Delay, delay)
		if img.Format == "anim" || img.Format == "ani" || img.Format == "png" || img.Format == "webp" {
			// These frames are complete snapshots.
			// Restore the canvas after each snapshot so a transparent pixel in
			// the next frame cannot retain content from the previous one.
			g.Disposal = append(g.Disposal, gif.DisposalPrevious)
		} else if disposal != nil {
			method := byte(0)
			if i < len(disposal) && disposal[i] >= 0 && disposal[i] <= 7 {
				method = byte(disposal[i])
			}
			g.Disposal = append(g.Disposal, method)
		}
	}
	if len(g.Image) == 0 {
		return errors.New("empty animation")
	}
	// Indexed retro formats expose full frames for palette cycling and flash.
	// Keep their raw frame geometry available to callers.
	switch img.Format {
	case "", "png", "webp":
		packGIF(g)
	}
	return gif.EncodeAll(w, g)
}

// packGIF shares a global table where possible. Only crop opaque, full
// snapshots: transparent GIF indices cannot erase pixels from a prior frame.
func packGIF(g *gif.GIF) {
	first := g.Image[0]
	if g.Config.Width == 0 {
		g.Config.Width, g.Config.Height = first.Rect.Max.X, first.Rect.Max.Y
	}
	g.Config.ColorModel = first.Palette
	bounds := image.Rect(0, 0, g.Config.Width, g.Config.Height)
	for _, p := range g.Image {
		if p.Rect != bounds || !p.Opaque() {
			return
		}
	}
	var tracker framearea.Tracker
	for i, p := range g.Image {
		r := tracker.Next(p)
		if r.Empty() {
			r = image.Rect(0, 0, 1, 1)
		}
		if r != bounds {
			delta := p.SubImage(r).(*image.Paletted)
			// A crop may use only the first few entries of a large local
			// table. Shorten the subimage's slice without remapping indices.
			n := 2
			for y := 0; y < r.Dy() && n < len(delta.Palette); y++ {
				row := delta.Pix[y*delta.Stride:][:r.Dx()]
				n = max(n, int(slices.Max(row))+1)
			}
			if n < len(delta.Palette) {
				delta.Palette = delta.Palette[:n]
			}
			g.Image[i] = delta
		}
	}
	g.Disposal = nil
}

func gifColor(src image.Image, x, y int) color.NRGBA {
	if p, ok := src.(*image.NRGBA); ok {
		c := p.NRGBAAt(x, y)
		if c.A == 0 {
			return color.NRGBA{}
		}
		c.A = 255
		return c
	}
	c := rasterconvert.StraightAt(src, x, y)
	if c.A == 0 {
		return color.NRGBA{}
	}
	c.A = 65535
	return rasterconvert.Narrow(c)
}

func palettedForGIF(src image.Image) (*image.Paletted, error) {
	b := src.Bounds()
	if b.Empty() || b.Dx() > math.MaxUint16 || b.Dy() > math.MaxUint16 {
		return nil, errors.New("invalid GIF dimensions")
	}
	if p, ok := src.(*image.Paletted); ok && len(p.Palette) <= 256 {
		// image/gif reads the palette and strided pixels without modifying them.
		return p, nil
	}
	if err := imagelimit.Dimensions(b.Dx(), b.Dy()); err != nil {
		return nil, err
	}
	dst := image.NewPaletted(b, nil)
	// Open addressing keeps the exact-color pass on the stack. A slot holds
	// a palette index plus one, and at least half the slots remain empty.
	var indices [512]uint16
	n := 0
	var palette [256]color.NRGBA
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := gifColor(src, x, y)
			key := rasterconvert.Key(c) | uint32(c.A)<<24
			slot := (key * 0x9e3779b1) >> 23
			for indices[slot] != 0 && palette[indices[slot]-1] != c {
				slot = (slot + 1) % uint32(len(indices))
			}
			if indices[slot] == 0 {
				if n == len(palette) {
					return quantizeGIF(src, dst)
				}
				palette[n] = c
				n++
				indices[slot] = uint16(n)
			}
			dst.Pix[dst.PixOffset(x, y)] = byte(indices[slot] - 1)
		}
	}
	dst.Palette = gifPalette(slices.Clone(palette[:n]))
	return dst, nil
}

func gifPalette(colors []color.NRGBA) color.Palette {
	p := make(color.Palette, len(colors))
	for i := range colors {
		p[i] = &colors[i]
	}
	return p
}

// Sample the whole frame with bounded storage. Reserve transparency even
// when the only transparent pixel falls between samples.
func quantizeGIF(src image.Image, dst *image.Paletted) (*image.Paletted, error) {
	b := dst.Rect
	const maxSamples = 2048
	// Deterministic reservoir sampling avoids a stride aligned to image patterns.
	rng := rand.New(rand.NewPCG(1, 2))
	visible := 0
	var samples [maxSamples]uint32
	keys := samples[:0]
	transparent := false
	nrgba, _ := src.(*image.NRGBA)
	if nrgba != nil && nrgba.Opaque() {
		// Choose positions before reading their colors. On large opaque
		// photographs most pixels never enter the reservoir.
		visible = b.Dx() * b.Dy()
		for i := range visible {
			k := i
			if i >= maxSamples {
				k = rng.IntN(i + 1)
				if k >= maxSamples {
					continue
				}
			} else {
				keys = keys[:k+1]
			}
			pos := (i/b.Dx())*nrgba.Stride + 4*(i%b.Dx())
			p := nrgba.Pix[pos : pos+3]
			keys[k] = rasterconvert.Key(color.NRGBA{R: p[0], G: p[1], B: p[2], A: 255})
		}
	} else {
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				c := gifColor(src, x, y)
				if c.A == 0 {
					transparent = true
					continue
				}
				visible++
				if len(keys) < maxSamples {
					keys = append(keys, rasterconvert.Key(c))
				} else if k := rng.IntN(visible); k < maxSamples {
					keys[k] = rasterconvert.Key(c)
				}
			}
		}
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	limit := 256
	// A seven-bit table reduces LZW code sizes on photographic images.
	// Keep every entry when the sampled colors still fit in eight bits.
	if visible > maxSamples && len(keys) > limit {
		limit = 128
	}
	if transparent {
		limit--
	}
	colors, err := rasterconvert.MedianCutColors(context.Background(), keys, limit)
	if err != nil {
		return nil, err
	}
	dst.Palette = gifPalette(colors)
	if transparent {
		dst.Palette = append(dst.Palette, color.Transparent)
	}

	// Cache the nearest palette entry per 5-bit RGB cell. A zero entry
	// means unvisited, so store the index plus one.
	var cache [1 << 15]uint16
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			var c color.NRGBA
			if nrgba != nil {
				c = nrgba.NRGBAAt(x, y)
			} else {
				c = gifColor(src, x, y)
			}
			i := dst.PixOffset(x, y)
			if c.A == 0 {
				dst.Pix[i] = byte(len(colors))
				continue
			}
			cell := int(c.R>>3)<<10 | int(c.G>>3)<<5 | int(c.B>>3)
			if cache[cell] == 0 {
				best := math.MaxInt
				for j, p := range colors {
					r, g, b := int(c.R)-int(p.R), int(c.G)-int(p.G), int(c.B)-int(p.B)
					if d := r*r + g*g + b*b; d < best {
						cache[cell] = uint16(j + 1)
						best = d
					}
				}
			}
			dst.Pix[i] = byte(cache[cell] - 1)
		}
	}
	return dst, nil
}
