package picsetgo

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"io"
	"math"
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
		return gif.Encode(w, img.Image, nil)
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
		g.Image = append(g.Image, palettedForGIF(frame.Image))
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
	return gif.EncodeAll(w, g)
}

func palettedForGIF(src image.Image) *image.Paletted {
	if p, ok := src.(*image.Paletted); ok {
		clone := image.NewPaletted(p.Rect, append([]color.Color(nil), p.Palette...))
		clone.Stride = p.Stride
		clone.Pix = append([]uint8(nil), p.Pix...)
		return clone
	}
	// Masked IFF frames use direct-color Go images even when their colors fit
	// in a GIF palette. Preserve those colors and their transparent pixels.
	if exact := exactGIFPalette(src); exact != nil {
		return exact
	}
	pal := palette.Plan9
	transparent := false
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y && !transparent; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			if _, _, _, a := src.At(x, y).RGBA(); a == 0 {
				transparent = true
				break
			}
		}
	}
	if transparent {
		// Reserve one slot for transparency, keeping black and white. Dropping
		// the second Plan9 entry leaves 255 opaque colors for quantization.
		pal = append(color.Palette{palette.Plan9[0]}, palette.Plan9[2:]...)
		pal = append(pal, color.Transparent)
	}
	dst := image.NewPaletted(src.Bounds(), pal)
	draw.FloydSteinberg.Draw(dst, src.Bounds(), src, src.Bounds().Min)
	if transparent {
		for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
			for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
				if _, _, _, a := src.At(x, y).RGBA(); a == 0 {
					dst.SetColorIndex(x, y, 255)
				}
			}
		}
	}
	return dst
}

// exactGIFPalette returns nil when the image needs color quantization. GIF
// supports binary transparency, so visible colors become opaque and invisible
// colors share one transparent palette entry regardless of their hidden RGB.
func exactGIFPalette(src image.Image) *image.Paletted {
	var pal color.Palette
	indices := make(map[color.NRGBA]uint8)
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			if c.A == 0 {
				c = color.NRGBA{}
			} else {
				c.A = 255
			}
			if _, ok := indices[c]; !ok {
				if len(pal) == 256 {
					return nil
				}
				indices[c] = uint8(len(pal))
				pal = append(pal, c)
			}
		}
	}
	// Allocate the pixel buffer only after confirming that no quantization is
	// needed, avoiding a discarded full-size buffer for photographic frames.
	dst := image.NewPaletted(src.Bounds(), pal)
	for y := src.Bounds().Min.Y; y < src.Bounds().Max.Y; y++ {
		for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
			c := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			if c.A == 0 {
				c = color.NRGBA{}
			} else {
				c.A = 255
			}
			dst.SetColorIndex(x, y, indices[c])
		}
	}
	return dst
}
