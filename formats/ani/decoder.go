// Package ani decodes Windows RIFF ACON animated cursors.
package ani

import (
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/winicon"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "ani" }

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

func (a *animationFile) inspect() (image.Config, error) {
	return a.canvas(func(i int) (image.Config, error) {
		return winicon.DecodeConfig(a.icons[i])
	})
}

// Embedded ICO and CUR headers supply their own geometry. The cx, cy,
// bit count and plane fields in the ANI header are reserved in icon mode.
func (a *animationFile) canvas(read func(int) (image.Config, error)) (image.Config, error) {
	used := make([]bool, len(a.icons))
	for _, index := range a.sequence {
		used[index] = true
	}
	var uniquePixels, bytes int64
	var width, height int
	var first image.Config
	for i := range a.icons {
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
		if i == a.sequence[0] {
			first = cfg
		}
	}
	// Repeated indices share their source pixels, but animation export may
	// allocate a whole canvas per playback step.
	if int64(width)*int64(height)*int64(len(a.sequence)) > imagelimit.MaxPixels {
		return image.Config{}, fmt.Errorf("ANI playback canvases exceed pixel limit")
	}
	if first.Width != width || first.Height != height {
		first.ColorModel = transparentModel(first.ColorModel)
		first.Width, first.Height = width, height
	}
	return first, nil
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	a, err := parse(data)
	if err != nil {
		return nil, err
	}
	if _, err := a.inspect(); err != nil {
		return nil, err
	}

	images := make([]image.Image, len(a.icons))
	meta := make([]map[string]any, len(a.icons))
	var warnings []string
	// Recheck actual sizes: a corrupt raster may fall back to a different
	// directory entry from the one selected by its header.
	canvas, err := a.canvas(func(i int) (image.Config, error) {
		frame, err := winicon.Decode(a.icons[i])
		if err != nil {
			return image.Config{}, err
		}
		images[i] = frame.Image
		meta[i] = frame.Meta
		meta[i]["format"] = frame.Format
		for _, warning := range frame.Warnings {
			warnings = append(warnings, fmt.Sprintf("ANI source frame %d: %s", i, warning))
		}
		return image.Config{Width: frame.Bounds().Dx(), Height: frame.Bounds().Dy(), ColorModel: frame.ColorModel()}, nil
	})
	if err != nil {
		return nil, err
	}
	bounds := image.Rect(0, 0, canvas.Width, canvas.Height)
	frames := make([]picsetgo.AnimationFrame, len(a.sequence))
	for i, index := range a.sequence {
		if images[index].Bounds() != bounds {
			images[index] = &paddedFrame{Image: images[index], bounds: bounds}
		}
		frames[i] = picsetgo.AnimationFrame{Image: images[index], Delay: a.delays[i]}
	}
	out := &picsetgo.Image{Image: frames[0].Image, Frames: frames, Format: "ani", Warnings: warnings,
		Meta: map[string]any{
			"width": canvas.Width, "height": canvas.Height, "frameCount": len(frames),
			"sourceFrameCount": len(images), "sequence": a.sequence, "sourceFrames": meta,
			"defaultRateJiffies": a.defaultRate, "ratesJiffies": a.rates,
		},
	}
	first := meta[a.sequence[0]]
	if x, ok := first["hotspotX"]; ok {
		out.Meta["hotspotX"], out.Meta["hotspotY"] = x, first["hotspotY"]
	}
	return out, nil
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
