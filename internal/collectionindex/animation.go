package collectionindex

import (
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
)

func animationBackground(format string, a *metadata.AnimationMetadata) *image.Uniform {
	// WebP supplies its canvas background in ANIM. APNG always clears
	// to transparent. GIFs with transparency use a transparent background.
	background := image.Transparent
	if (format == "webp" || format == "gif") && len(a.BackgroundColor) == 9 {
		b, err := hex.DecodeString(a.BackgroundColor[1:])
		if err == nil {
			background = image.NewUniform(color.NRGBA{R: b[0], G: b[1], B: b[2], A: b[3]})
		}
		if format == "gif" {
			for _, f := range a.FrameMetadata {
				if f.TransparentIndex != nil {
					background = image.Transparent
					break
				}
			}
		}
	}
	return background
}

// Frames indexes displayed canvases. Only dependent rectangles are decoded.
// An APNG poster is separate from the animation's initially empty canvas.
func Frames(format string, a *metadata.AnimationMetadata, poster, wide bool, read func(int, picsetgo.DecodeLimits) (image.Image, error)) []picsetgo.CollectionEntry {
	if a == nil {
		return nil
	}
	w, h := a.CanvasWidth, a.CanvasHeight
	var out []picsetgo.CollectionEntry
	if poster {
		out = append(out, picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryImage, Width: w, Height: h}})
	}
	background := animationBackground(format, a)
	start := 0
	for i, f := range a.FrameMetadata {
		off := a.FrameOffsets[i]
		if f.Width == w && f.Height == h && a.BlendModes[i] == "source" && a.DisposalMethods[i] != "previous" {
			start = i
		}
		from := start
		info := picsetgo.EntryInfo{Kind: picsetgo.EntryFrame, Width: w, Height: h, X: off.X, Y: off.Y, SourceIndex: i, Ticks: f.Ticks, TimeBase: f.TimeBase, Delay: int((100*uint64(f.Ticks) + uint64(f.TimeBase)/2) / uint64(f.TimeBase))}
		out = append(out, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			bpp := 4
			if wide {
				bpp = 8
			}
			if err := l.CheckRaster(w, h, bpp); err != nil {
				return nil, err
			}
			bounds := image.Rect(0, 0, w, h)
			var dst draw.Image
			if wide {
				dst = image.NewNRGBA64(bounds)
			} else {
				dst = image.NewNRGBA(bounds)
			}
			if background != image.Transparent {
				draw.Draw(dst, bounds, background, image.Point{}, draw.Src)
			}
			budget := imagelimit.MaxPixels
			for j := from; j <= i; j++ {
				f, off := a.FrameMetadata[j], a.FrameOffsets[j]
				r := image.Rect(0, 0, f.Width, f.Height).Add(image.Pt(off.X, off.Y))
				if !r.In(bounds) {
					return nil, errors.New("frame outside canvas")
				}
				if j < i && a.DisposalMethods[j] == "previous" {
					continue
				}
				budget -= f.Width * f.Height
				if budget < 0 {
					return nil, picsetgo.ErrDecodeLimit
				}
				if j < i && a.DisposalMethods[j] == "background" {
					draw.Draw(dst, r, background, image.Point{}, draw.Src)
					continue
				}
				// The canvas and one decompressed rectangle coexist.
				if err := l.CheckBytes(int64(w*h+f.Width*f.Height) * int64(bpp)); err != nil {
					return nil, err
				}
				src, err := read(j, l)
				if err != nil {
					return nil, err
				}
				if src.Bounds().Size() != r.Size() {
					return nil, errors.New("frame size differs from header")
				}
				op := draw.Src
				if a.BlendModes[j] == "over" {
					op = draw.Over
				}
				draw.Draw(dst, r, src, src.Bounds().Min, op)
			}
			return &picsetgo.Image{Image: dst, Format: format}, nil
		}})
		if f.Width == w && f.Height == h && a.DisposalMethods[i] == "background" {
			start = i + 1
		}
	}
	return out
}

// DecodeAnimation retains each displayed canvas and reads each rectangle
// once. Reuse an earlier displayed frame as the starting point after a
// restore-previous step. A separate APNG poster never enters this timeline.
func DecodeAnimation(format string, a *metadata.AnimationMetadata, wide bool, l picsetgo.DecodeLimits, read func(int, picsetgo.DecodeLimits) (image.Image, error)) (*picsetgo.Image, error) {
	w, h, n := a.CanvasWidth, a.CanvasHeight, len(a.FrameMetadata)
	bpp := 4
	if wide {
		bpp = 8
	}
	if err := l.CheckRaster(w, h, bpp); err != nil {
		return nil, err
	}
	if n == 0 || n > picsetgo.MaxCollectionEntries {
		return nil, picsetgo.ErrDecodeLimit
	}
	size := int64(w) * int64(h) * int64(bpp)
	if err := l.CheckBytes(size * int64(n+1)); err != nil {
		return nil, err
	}
	if l.MaxDecodedBytes == 0 || l.MaxDecodedBytes > imagelimit.MaxBytes {
		l.MaxDecodedBytes = imagelimit.MaxBytes
	}
	bounds := image.Rect(0, 0, w, h)
	background := animationBackground(format, a)
	var base image.Image = background
	var clearRect image.Rectangle
	frames := make([]picsetgo.AnimationFrame, n)
	timing := make([]picsetgo.FrameTiming, n)
	for i, f := range a.FrameMetadata {
		off := a.FrameOffsets[i]
		r := image.Rect(0, 0, f.Width, f.Height).Add(image.Pt(off.X, off.Y))
		if !r.In(bounds) {
			return nil, errors.New("frame outside canvas")
		}
		limits := l
		limits.MaxDecodedBytes -= int(size) * (i + 1)
		src, err := read(i, limits)
		if err != nil {
			return nil, err
		}
		if src.Bounds().Size() != r.Size() {
			return nil, errors.New("frame size differs from header")
		}
		var dst draw.Image
		if wide {
			dst = image.NewNRGBA64(bounds)
		} else {
			dst = image.NewNRGBA(bounds)
		}
		op := draw.Src
		if a.BlendModes[i] == "over" {
			op = draw.Over
		}
		if r != bounds || op == draw.Over {
			draw.Draw(dst, bounds, base, image.Point{}, draw.Src)
			if !clearRect.Empty() {
				draw.Draw(dst, clearRect, background, image.Point{}, draw.Src)
			}
		}
		draw.Draw(dst, r, src, src.Bounds().Min, op)
		frames[i] = picsetgo.AnimationFrame{Image: dst, Delay: int((100*uint64(f.Ticks) + uint64(f.TimeBase)/2) / uint64(f.TimeBase))}
		timing[i] = picsetgo.FrameTiming{Ticks: f.Ticks, TimeBase: f.TimeBase}
		if a.DisposalMethods[i] != "previous" {
			base, clearRect = dst, image.Rectangle{}
			if a.DisposalMethods[i] == "background" {
				clearRect = r
			}
		}
	}
	return &picsetgo.Image{
		Image: frames[0].Image, Frames: frames, Format: format,
		Meta: map[string]any{"width": w, "height": h, "plays": *a.LoopCount, "frameTiming": timing},
	}, nil
}
