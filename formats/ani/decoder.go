// Package ani decodes Windows RIFF ACON animated cursors.
package ani

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/anifile"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/winicon"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "ani" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(true), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "ani", Description: "Windows animated cursor",
		Extensions: []string{".ani"}, MimeTypes: []string{"application/x-navi-animation"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "ACON"
}

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

// Decode reads an animated cursor including all playback steps.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig buffers the RIFF form and checks the frame headers to determine
// the playback canvas size. It does not decompress any pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return image.Config{}, err
	}
	a, err := parse(data)
	if err != nil {
		return image.Config{}, err
	}
	return a.inspect()
}

type animationFile anifile.File

func parse(data []byte) (*animationFile, error) {
	f, err := anifile.Parse(data)
	return (*animationFile)(f), err
}

func (a *animationFile) inspect() (image.Config, error) {
	return a.canvas(func(i int) (image.Config, error) { return winicon.DecodeConfig(a.Icons[i]) })
}

// Embedded ICO and CUR headers supply their own geometry. The cx, cy,
// bit count and plane fields in the ANI header are reserved in icon mode.
func (a *animationFile) canvas(read func(int) (image.Config, error)) (image.Config, error) {
	used := make([]bool, len(a.Icons))
	for _, index := range a.Sequence {
		used[index] = true
	}
	var uniquePixels, bytes int64
	var width, height int
	var first image.Config
	for i := range a.Icons {
		cfg, err := read(i)
		if err != nil {
			return image.Config{}, fmt.Errorf("ANI source frame %d: %w", i, err)
		}
		pixels := int64(cfg.Width) * int64(cfg.Height)
		uniquePixels += pixels
		if wideColor(cfg.ColorModel) {
			bytes += pixels * 8
		} else {
			bytes += pixels * 4
		}
		if uniquePixels > imagelimit.MaxPixels || bytes > imagelimit.MaxBytes {
			return image.Config{}, fmt.Errorf("ANI source images exceed decoded size limit")
		}
		if used[i] {
			width, height = max(width, cfg.Width), max(height, cfg.Height)
		}
		if i == a.Sequence[0] {
			first = cfg
		}
	}
	// Repeated indices share their source pixels, but animation export may
	// allocate a whole canvas per playback step.
	if int64(width)*int64(height)*int64(len(a.Sequence)) > imagelimit.MaxPixels {
		return image.Config{}, fmt.Errorf("ANI playback canvases exceed pixel limit")
	}
	if first.Width != width || first.Height != height {
		first.ColorModel = transparentModel(first.ColorModel)
		first.Width, first.Height = width, height
	}
	return first, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	a, err := parse(data)
	if err != nil {
		return nil, err
	}
	var planned int64
	if _, err := a.canvas(func(i int) (image.Config, error) {
		cfg, err := winicon.DecodeConfig(a.Icons[i])
		if err != nil {
			return cfg, err
		}
		n, err := limits.RasterBytes(cfg)
		if err != nil {
			return cfg, err
		}
		planned += int64(n)
		return cfg, limits.CheckBytes(planned)
	}); err != nil {
		return nil, err
	}

	images := make([]image.Image, len(a.Icons))
	meta := make([]map[string]any, len(a.Icons))
	var warnings []string
	// Recheck actual sizes: a corrupt raster may fall back to a different
	// directory entry from the one selected by its header.
	var retained int64
	canvas, err := a.canvas(func(i int) (image.Config, error) {
		frame, err := winicon.DecodeLimited(a.Icons[i], limits, retained)
		if err != nil {
			return image.Config{}, err
		}
		cfg := image.Config{Width: frame.Bounds().Dx(), Height: frame.Bounds().Dy(), ColorModel: frame.ColorModel()}
		n, err := limits.RasterBytes(cfg)
		if err != nil {
			return image.Config{}, err
		}
		retained += int64(n)
		images[i] = frame.Image
		meta[i] = frame.Meta
		meta[i]["format"] = frame.Format
		for _, warning := range frame.Warnings {
			warnings = append(warnings, fmt.Sprintf("ANI source frame %d: %s", i, warning))
		}
		return cfg, nil
	})
	if err != nil {
		return nil, err
	}
	bounds := image.Rect(0, 0, canvas.Width, canvas.Height)
	frames := make([]picsetgo.AnimationFrame, len(a.Sequence))
	for i, index := range a.Sequence {
		if images[index].Bounds() != bounds {
			images[index] = &paddedFrame{Image: images[index], bounds: bounds}
		}
		frames[i] = picsetgo.AnimationFrame{Image: images[index], Delay: a.Delays[i]}
	}
	out := &picsetgo.Image{Image: frames[0].Image, Frames: frames, Format: "ani", Warnings: warnings,
		Meta: map[string]any{
			"width": canvas.Width, "height": canvas.Height, "frameCount": len(frames),
			"sourceFrameCount": len(images), "sequence": a.Sequence, "sourceFrames": meta,
			"defaultRateJiffies": a.DefaultRate, "ratesJiffies": a.Rates,
		},
	}
	first := meta[a.Sequence[0]]
	if x, ok := first["hotspotX"]; ok {
		out.Meta["hotspotX"], out.Meta["hotspotY"] = x, first["hotspotY"]
	}
	return out, nil
}

// Preview inspects all headers for the canvas but decodes only the
// first playback step, which can refer to any source icon.
func (Decoder) Preview(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	a, err := parse(data)
	if err != nil {
		return nil, err
	}
	cfg, err := a.inspect()
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	first, err := winicon.DecodeLimited(a.Icons[a.Sequence[0]], o.Limits(), 0)
	if err != nil {
		return nil, err
	}
	bounds := image.Rect(0, 0, cfg.Width, cfg.Height)
	if first.Bounds() != bounds {
		first.Image = &paddedFrame{Image: first.Image, bounds: bounds}
	}
	first.Format = "ani"
	first.Meta["width"], first.Meta["height"] = cfg.Width, cfg.Height
	return first, nil
}

// Keep each source at its original top-left and expose transparent padding
// without copying a full-size canvas for every stored frame.
type paddedFrame struct {
	image.Image
	bounds image.Rectangle
}

func (p *paddedFrame) Bounds() image.Rectangle { return p.bounds }
func (p *paddedFrame) ColorModel() color.Model { return transparentModel(p.Image.ColorModel()) }
func (p *paddedFrame) At(x, y int) color.Color {
	if !image.Pt(x, y).In(p.Image.Bounds()) {
		return color.Transparent
	}
	return p.Image.At(x, y)
}

func transparentModel(model color.Model) color.Model {
	if wideColor(model) {
		return color.NRGBA64Model
	}
	return color.NRGBAModel
}

func wideColor(model color.Model) bool {
	return model == color.RGBA64Model || model == color.NRGBA64Model || model == color.Gray16Model
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	a, err := parse(data)
	if err != nil {
		return nil, err
	}
	hotspots := make([]image.Point, len(a.Icons))
	cfg, err := a.canvas(func(i int) (image.Config, error) {
		config, hot, err := winicon.Inspect(a.Icons[i])
		if hot != nil {
			hotspots[i] = *hot
		}
		return config, err
	})
	if err != nil {
		return nil, err
	}
	bounds := image.Rect(0, 0, cfg.Width, cfg.Height)
	out := make([]picsetgo.CollectionEntry, len(a.Sequence))
	for i, index := range a.Sequence {
		out[i] = picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: picsetgo.EntryFrame, Width: cfg.Width, Height: cfg.Height, Delay: a.Delays[i], Ticks: a.Rates[i], TimeBase: 60, SourceIndex: i, HotspotX: hotspots[index].X, HotspotY: hotspots[index].Y}, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			frame, err := winicon.DecodeLimited(a.Icons[index], l, 0)
			if err != nil {
				return nil, err
			}
			if frame.Bounds() != bounds {
				frame.Image = &paddedFrame{Image: frame.Image, bounds: bounds}
			}
			frame.Format = d.Format()
			return frame, nil
		}}
	}
	return out, nil
}
