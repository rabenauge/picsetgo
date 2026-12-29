package picsetgo

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
)

// PixelStatus describes decoded samples, independent of file size, metadata
// and encoder settings. Only PixelsIdentical confirms a complete match.
type PixelStatus string

const (
	PixelsIdentical  PixelStatus = "identical"
	PixelsChanged    PixelStatus = "changed"
	PixelsUnverified PixelStatus = "unverified"
)

// PixelInfo describes the decoded raster, not the container's storage depth.
// A still has one frame. SampleBits is zero for an unknown sample model.
type PixelInfo struct {
	Format      string `json:"format,omitempty"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Frames      int    `json:"frames"`
	SampleBits  int    `json:"sampleBits,omitempty"`
	Indexed     bool   `json:"indexed,omitempty"`
	PaletteSize int    `json:"paletteSize,omitempty"`
	Float       bool   `json:"float,omitempty"`
}

// PixelReport compares decoded frames in order. CompareEncodedPixels uses
// the displayed GIF canvases for APNG and animated WebP exports.
// Channel deltas use straight 16-bit RGBA (0 to 65535). Counts overlap:
// a pixel with both color and alpha changes contributes once to ChangedPixels.
// Missing frames and frames with different geometry are reported separately.
type PixelReport struct {
	Status            PixelStatus `json:"status"`
	Reason            string      `json:"reason,omitempty"`
	Source            PixelInfo   `json:"source"`
	Output            PixelInfo   `json:"output"`
	ComparedPixels    uint64      `json:"comparedPixels"`
	ChangedPixels     uint64      `json:"changedPixels"`
	ColorChanges      uint64      `json:"colorChanges"`
	AlphaChanges      uint64      `json:"alphaChanges"`
	HiddenRGBChanges  uint64      `json:"hiddenRGBChanges"`
	LostTransparency  uint64      `json:"lostTransparency"` // Non-opaque to opaque.
	LostPartialAlpha  uint64      `json:"lostPartialAlpha"` // Partial to transparent or opaque.
	FloatChanges      uint64      `json:"floatChanges"`
	MaxRGBDelta       uint16      `json:"maxRGBDelta"`
	MaxAlphaDelta     uint16      `json:"maxAlphaDelta"`
	GeometryChanges   int         `json:"geometryChanges"`
	FirstChangedFrame *int        `json:"firstChangedFrame,omitempty"`
}

// CompareEncodedPixels decodes the final output under limits and compares
// it with the image passed to the encoder. Import the destination decoder.
// Missing or failed readback returns PixelsUnverified and a reason, allowing
// callers to keep an otherwise successful export. Cancellation is an error.
func CompareEncodedPixels(ctx context.Context, src *Image, format string, data []byte, limits DecodeLimits) (PixelReport, error) {
	if err := ctx.Err(); err != nil {
		return PixelReport{}, err
	}
	if src == nil || nilInterface(src.Image) {
		return PixelReport{}, errors.New("pixel comparison requires a source image")
	}
	format = normalizeFormatName(format)
	r := PixelReport{Status: PixelsUnverified, Source: pixelInfo(src), Output: PixelInfo{Format: format}}
	var dst *Image
	var err error
	if format == "apng" {
		dst, err = DecodeAnimation(data, limits)
	} else {
		dst, err = decodeLimited(ctx, data, limits, nil)
	}
	if err != nil {
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		r.Reason = fmt.Sprintf("Cannot verify %s pixels: %v", format, err)
		return r, nil
	}
	if dst.Format != format && !(format == "apng" && dst.Format == "png") && !(format == "xyze" && dst.Format == "radiance") {
		r.Reason = fmt.Sprintf("Expected %s output, decoded %s instead.", format, dst.Format)
		return r, nil
	}
	if src.Format == "gif" && len(src.Frames) > 0 && (format == "apng" || format == "webp") && len(dst.Frames) > 0 {
		p, e := src.Playback()
		if e != nil {
			return r, e
		}
		r, err = comparePlayback(ctx, src, dst, p)
	} else {
		r, err = ComparePixels(ctx, src, dst)
	}
	r.Output.Format = format
	return r, err
}

type floatRaster interface {
	PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32)
}

func pixelInfo(img *Image) PixelInfo {
	size := img.Bounds().Size()
	p := PixelInfo{Format: img.Format, Width: size.X, Height: size.Y, Frames: max(1, len(img.Frames))}
	if img.Format == "gif" {
		if w, ok := img.Meta["width"].(int); ok && w > 0 {
			p.Width = w
		}
		if h, ok := img.Meta["height"].(int); ok && h > 0 {
			p.Height = h
		}
	}
	if _, ok := img.Image.(floatRaster); ok {
		p.Float, p.SampleBits = true, 32
	} else if palette, ok := img.ColorModel().(color.Palette); ok {
		p.Indexed, p.SampleBits, p.PaletteSize = true, 8, len(palette)
		for _, c := range palette {
			switch c.(type) {
			case color.RGBA64, color.NRGBA64, color.Gray16, color.Alpha16:
				p.SampleBits = 16
			}
		}
	} else {
		switch img.ColorModel() {
		case color.Gray16Model, color.RGBA64Model, color.NRGBA64Model, color.Alpha16Model:
			p.SampleBits = 16
		case color.GrayModel, color.RGBAModel, color.NRGBAModel, color.AlphaModel, color.YCbCrModel, color.CMYKModel:
			p.SampleBits = 8
		}
	}
	return p
}

func pixelFrame(img *Image, n int) image.Image {
	if len(img.Frames) > 0 {
		return img.Frames[n].Image
	}
	return img.Image
}

// ComparePixels compares already decoded images without allocating a difference
// raster or changing the inputs. Pixel positions in stills are relative to the
// top left. For animations, frame offsets are part of the geometry.
func ComparePixels(ctx context.Context, src, dst *Image) (PixelReport, error) {
	return comparePlayback(ctx, src, dst, nil)
}

func comparePlayback(ctx context.Context, src, dst *Image, p *Playback) (PixelReport, error) {
	if err := ctx.Err(); err != nil {
		return PixelReport{}, err
	}
	if src == nil || dst == nil || nilInterface(src.Image) || nilInterface(dst.Image) {
		return PixelReport{}, errors.New("pixel comparison requires two images")
	}
	r := PixelReport{Source: pixelInfo(src), Output: pixelInfo(dst)}
	n := min(r.Source.Frames, r.Output.Frames)
	compare := func(i int, a image.Image) error {
		if i >= n {
			return nil
		}
		b := pixelFrame(dst, i)
		if nilInterface(a) || nilInterface(b) {
			return fmt.Errorf("missing pixels for frame %d", i)
		}
		before := r.ChangedPixels
		bounds, other := a.Bounds(), b.Bounds()
		if bounds.Empty() || other.Empty() {
			return fmt.Errorf("empty raster for frame %d", i)
		}
		geometry := bounds.Size() != other.Size() || (n > 1 && bounds.Min != other.Min)
		if geometry {
			r.GeometryChanges++
		} else if err := r.compareFrame(ctx, a, b); err != nil {
			return err
		}
		if (geometry || before != r.ChangedPixels) && r.FirstChangedFrame == nil {
			r.FirstChangedFrame = new(i)
		}
		return nil
	}
	if p != nil {
		if err := p.ForEach(compare); err != nil {
			return PixelReport{}, err
		}
	} else {
		for i := range n {
			if err := compare(i, pixelFrame(src, i)); err != nil {
				return PixelReport{}, err
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return PixelReport{}, err
	}
	switch {
	case r.ChangedPixels != 0 || r.GeometryChanges != 0 || r.Source.Frames != r.Output.Frames || r.Source.Width != r.Output.Width || r.Source.Height != r.Output.Height:
		r.Status = PixelsChanged
	case r.Reason != "":
		r.Status = PixelsUnverified
	default:
		r.Status = PixelsIdentical
	}
	return r, nil
}

func (r *PixelReport) compareFrame(ctx context.Context, a, b image.Image) error {
	af, fa := a.(floatRaster)
	bf, fb := b.(floatRaster)
	if fa != fb {
		r.Reason = "Only one raster exposes linear floating-point samples. The comparison covers display pixels only."
	}
	bounds := a.Bounds()
	offset := b.Bounds().Min.Sub(bounds.Min)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			u, v := x+offset.X, y+offset.Y
			c, d := straightPixel(a, x, y), straightPixel(b, u, v)
			different := c != d
			if fa && fb && linearBits(af, x, y) != linearBits(bf, u, v) {
				r.FloatChanges++
				different = true
			}
			r.ComparedPixels++
			if !different {
				continue
			}
			r.ChangedPixels++
			if c.R != d.R || c.G != d.G || c.B != d.B {
				r.ColorChanges++
				if c.A == 0 && d.A == 0 {
					r.HiddenRGBChanges++
				}
				r.MaxRGBDelta = max(r.MaxRGBDelta, channelDelta(c.R, d.R), channelDelta(c.G, d.G), channelDelta(c.B, d.B))
			}
			if c.A != d.A {
				r.AlphaChanges++
				if d.A == 65535 {
					r.LostTransparency++
				}
				if c.A > 0 && c.A < 65535 && (d.A == 0 || d.A == 65535) {
					r.LostPartialAlpha++
				}
				r.MaxAlphaDelta = max(r.MaxAlphaDelta, channelDelta(c.A, d.A))
			}
		}
	}
	return nil
}

func linearBits(img floatRaster, x, y int) [4]uint32 {
	r, g, b, a := img.PremultipliedRGBAFloat32At(x, y)
	return [4]uint32{math.Float32bits(r), math.Float32bits(g), math.Float32bits(b), math.Float32bits(a)}
}

func channelDelta(a, b uint16) uint16 { return max(a, b) - min(a, b) }

// Avoid an associated-alpha round trip, including at alpha zero.
func straightPixel(img image.Image, x, y int) color.NRGBA64 {
	switch p := img.(type) {
	case *image.NRGBA64:
		return p.NRGBA64At(x, y)
	case *image.NRGBA:
		return expandPixel(p.NRGBAAt(x, y))
	case *image.Gray, *image.Gray16, *image.RGBA, *image.RGBA64, *image.YCbCr:
		c := p.(image.RGBA64Image).RGBA64At(x, y)
		if c.A == 65535 {
			return color.NRGBA64(c)
		}
		if c.A == 0 {
			return color.NRGBA64{}
		}
		return color.NRGBA64Model.Convert(c).(color.NRGBA64)
	}
	c := img.At(x, y)
	if n, ok := c.(color.NRGBA); ok {
		return expandPixel(n)
	}
	return color.NRGBA64Model.Convert(c).(color.NRGBA64)
}

func expandPixel(c color.NRGBA) color.NRGBA64 {
	return color.NRGBA64{R: uint16(c.R) * 257, G: uint16(c.G) * 257, B: uint16(c.B) * 257, A: uint16(c.A) * 257}
}

// String summarizes the comparison without exposing source samples.
func (r PixelReport) String() string {
	if r.Output.Frames == 0 {
		return "Pixels unverified. " + r.Reason
	}
	var parts []string
	if r.Status == PixelsUnverified {
		parts = append(parts, "Pixel equality could not be verified.")
	}
	if r.Source.Frames != r.Output.Frames {
		direction := "decreased"
		if r.Output.Frames > r.Source.Frames {
			direction = "increased"
		}
		parts = append(parts, fmt.Sprintf("Frame count %s from %d to %d.", direction, r.Source.Frames, r.Output.Frames))
	}
	if r.Source.Width != r.Output.Width || r.Source.Height != r.Output.Height {
		parts = append(parts, fmt.Sprintf("Canvas changed from %d × %d to %d × %d.", r.Source.Width, r.Source.Height, r.Output.Width, r.Output.Height))
	}
	if r.GeometryChanges > 0 {
		parts = append(parts, fmt.Sprintf("Dimensions or offsets differed in %d frame pairs, so their pixels were skipped.", r.GeometryChanges))
	}
	switch {
	case r.ChangedPixels > 0:
		parts = append(parts, fmt.Sprintf("%d of %d compared pixels changed.", r.ChangedPixels, r.ComparedPixels))
	case r.ComparedPixels == 1:
		parts = append(parts, "The compared pixel matches.")
	case r.ComparedPixels > 1:
		parts = append(parts, fmt.Sprintf("All %d compared pixels match.", r.ComparedPixels))
	}
	if r.FirstChangedFrame != nil && (r.Source.Frames > 1 || r.Output.Frames > 1) {
		parts = append(parts, fmt.Sprintf("The first differing frame has index %d.", *r.FirstChangedFrame))
	}
	if r.Source.SampleBits > r.Output.SampleBits && r.Output.SampleBits > 0 {
		parts = append(parts, fmt.Sprintf("Decoded sample depth decreased from %d to %d bits.", r.Source.SampleBits, r.Output.SampleBits))
	}
	if r.Output.Indexed && (!r.Source.Indexed || r.Source.PaletteSize != r.Output.PaletteSize) {
		parts = append(parts, fmt.Sprintf("Output palette has %d entries.", r.Output.PaletteSize))
	}
	if r.ColorChanges > 0 {
		parts = append(parts, fmt.Sprintf("RGB changed in %d pixels (maximum channel difference %d/65535).", r.ColorChanges, r.MaxRGBDelta))
	}
	if r.HiddenRGBChanges > 0 {
		parts = append(parts, fmt.Sprintf("RGB changed under %d fully transparent pixels.", r.HiddenRGBChanges))
	}
	if r.AlphaChanges > 0 {
		parts = append(parts, fmt.Sprintf("Alpha changed in %d pixels (maximum difference %d/65535).", r.AlphaChanges, r.MaxAlphaDelta))
	}
	if r.LostTransparency > 0 {
		parts = append(parts, fmt.Sprintf("%d pixels lost transparency.", r.LostTransparency))
	}
	if r.LostPartialAlpha > 0 {
		parts = append(parts, fmt.Sprintf("%d partial alpha values became opaque or fully transparent.", r.LostPartialAlpha))
	}
	if r.FloatChanges > 0 {
		parts = append(parts, fmt.Sprintf("Linear floating-point samples changed in %d pixels.", r.FloatChanges))
	}
	if r.Reason != "" {
		parts = append(parts, r.Reason)
	}
	return strings.Join(parts, " ")
}
