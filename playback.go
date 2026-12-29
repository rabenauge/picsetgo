package picsetgo

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"math"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// FrameTiming gives a duration in seconds as Ticks / TimeBase. An Image
// can supply []FrameTiming in Meta["frameTiming"] for sub-centisecond timing.
type FrameTiming struct {
	Ticks    uint32 `json:"ticks"`
	TimeBase uint32 `json:"timeBase"`
}

// Playback describes a sequence of displayed canvases. Plays counts complete
// traversals, including the first. Zero means infinite playback.
type Playback struct {
	Size   image.Point
	Plays  uint32
	Timing []FrameTiming
	source *Image
}

// Playback prepares an image for export as full frames. Callers may set
// Meta["plays"] to a uint32 for a custom sequence. GIF retains its native
// repeat count in Meta["loopCount"]. The source must stay unchanged.
func (img *Image) Playback() (*Playback, error) {
	if img == nil || nilInterface(img.Image) || len(img.Frames) == 0 || len(img.Frames) > MaxCollectionEntries {
		return nil, errors.New("invalid animation frame count")
	}
	info := pixelInfo(img)
	p := &Playback{Size: image.Pt(info.Width, info.Height), source: img}
	if err := imagelimit.Dimensions(p.Size.X, p.Size.Y); err != nil {
		return nil, err
	}
	p.Plays, _ = img.Meta["plays"].(uint32)
	if img.Format == "gif" {
		if n, ok := img.Meta["loopCount"].(int); ok {
			if n < -1 || n > math.MaxUint16 {
				return nil, errors.New("invalid GIF repeat count")
			}
			if n < 0 {
				p.Plays = 1
			} else if n > 0 {
				p.Plays = uint32(n) + 1
			}
		}
	}
	exact, _ := img.Meta["frameTiming"].([]FrameTiming)
	rates, _ := img.Meta["ratesJiffies"].([]uint32)
	if exact != nil && len(exact) != len(img.Frames) {
		return nil, errors.New("animation timing count differs from frame count")
	}
	for i, f := range img.Frames {
		if nilInterface(f.Image) || f.Image.Bounds().Empty() {
			return nil, fmt.Errorf("empty frame %d", i)
		}
		b := f.Image.Bounds()
		fits := b.Size() == p.Size
		if img.Format == "gif" {
			fits = b.In(image.Rectangle{Max: p.Size})
		}
		if !fits {
			return nil, fmt.Errorf("frame %d does not fit animation canvas", i)
		}
		if f.Delay < 0 || uint64(f.Delay) > math.MaxUint32 {
			return nil, fmt.Errorf("invalid frame %d delay", i)
		}
		t := FrameTiming{uint32(f.Delay), 100}
		if exact != nil {
			t = exact[i]
		} else if img.Format == "ani" && len(rates) == len(img.Frames) {
			t = FrameTiming{rates[i], 60}
		}
		if t.TimeBase == 0 {
			return nil, fmt.Errorf("invalid frame %d time base", i)
		}
		p.Timing = append(p.Timing, t)
	}
	return p, nil
}

// ForEach visits displayed frames in order. The canvas is borrowed until
// the callback returns. GIF disposal is applied between callbacks.
func (p *Playback) ForEach(visit func(int, image.Image) error) error {
	img := p.source
	if img.Format != "gif" {
		for i, f := range img.Frames {
			if err := visit(i, f.Image); err != nil {
				return err
			}
		}
		return nil
	}
	bg := gifBackground(img)
	disposal, _ := img.Meta["disposal"].([]int)
	dst := image.NewNRGBA(image.Rectangle{Max: p.Size})
	draw.Draw(dst, dst.Bounds(), bg, image.Point{}, draw.Src)
	var previous *image.NRGBA
	for i, f := range img.Frames {
		b := f.Image.Bounds()
		var method int
		if i < len(disposal) {
			method = disposal[i]
		}
		if method == gif.DisposalPrevious {
			if previous == nil {
				previous = image.NewNRGBA(dst.Bounds())
			}
			draw.Draw(previous, b, dst, b.Min, draw.Src)
		}
		draw.Draw(dst, b, f.Image, b.Min, draw.Over)
		if err := visit(i, dst); err != nil {
			return err
		}
		switch method {
		case gif.DisposalPrevious:
			draw.Draw(dst, b, previous, b.Min, draw.Src)
		case gif.DisposalBackground:
			draw.Draw(dst, b, bg, image.Point{}, draw.Src)
		}
	}
	return nil
}

// A transparent index on any frame means the untouched logical screen
// and areas cleared by background disposal are transparent.
func gifBackground(img *Image) *image.Uniform {
	pal, _ := img.Meta["globalPalette"].(color.Palette)
	i, ok := img.Meta["backgroundIndex"].(int)
	if !ok || i < 0 || i >= len(pal) || pal[i] == nil {
		return image.Transparent
	}
	for _, f := range img.Frames {
		colors, _ := f.Image.ColorModel().(color.Palette)
		for _, c := range colors {
			if c == nil {
				continue
			}
			if _, _, _, a := c.RGBA(); a == 0 {
				return image.Transparent
			}
		}
	}
	return image.NewUniform(pal[i])
}

// DecodeAnimation decodes all displayed frames of APNG (excluding any
// separate poster), animated WebP and other registered animation formats.
// Ordinary images use DecodeWithLimits.
func DecodeAnimation(data []byte, l DecodeLimits) (*Image, error) {
	limits, err := l.normalized()
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limits.MaxInputBytes {
		return nil, ErrInputTooLarge
	}
	d := selectDecoder(data, registeredDecoders())
	if a, ok := d.(interface {
		DecodeAnimation([]byte, DecodeLimits) (*Image, error)
	}); ok {
		img, err := a.DecodeAnimation(data, limits)
		if err != nil {
			return nil, &DecodeError{Format: d.Format(), Err: err}
		}
		if img != nil {
			return img, nil
		}
	}
	return DecodeWithLimits(data, limits)
}
