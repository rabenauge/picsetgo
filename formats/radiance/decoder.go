// Package radiance reads and writes Radiance RGBE and XYZE images.
package radiance

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

const mimeType = "image/vnd.radiance"

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "radiance" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: d.Format(), Description: "Radiance HDR (RGBE and XYZE)",
		Extensions: []string{".hdr", ".pic", ".rgbe", ".xyze"}, MimeTypes: []string{mimeType}}
}

func (Decoder) Match(data []byte) bool { return matchPicture(data) }

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

// Decode reads a Radiance picture into a *picsetgo.Image containing an HDRImage.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

// DecodeConfig reads the header and reports the dimensions and preview model.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := readHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.NRGBA64Model, Width: h.width, Height: h.height}, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := readHeader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	raster := data[h.raster:]
	remaining, modes, err := scanlines(raster, h, nil)
	if err != nil {
		return nil, err
	}
	img := &HDRImage{
		bounds: image.Rect(0, 0, h.width, h.height), header: h,
		pixels: make([]pixel, h.width*h.height), linearRGB: h.toLinearSRGB(),
	}
	if _, _, err := scanlines(raster, h, img.pixels); err != nil {
		return nil, err
	}
	compression := "mixed"
	switch modes {
	case flatScanline:
		compression = "flat"
	case oldRLE:
		compression = "old-rle"
	case componentRLE:
		compression = "rle"
	}
	warnings := []string{"Radiance image.Image output is a Reinhard-tonemapped sRGB preview. Native HDR samples remain available."}
	if remaining != 0 {
		warnings = append(warnings, fmt.Sprintf("Radiance ignored %d bytes after the raster.", remaining))
	}
	mode := "rgbe"
	if h.encoding == xyzeFormat {
		mode = "xyze"
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Warnings: warnings, Meta: map[string]any{
		"width": h.width, "height": h.height, "encoding": mode,
		"orientation": fmt.Sprintf("%s %d %s %d", h.major.tag, h.major.length, h.minor.tag, h.minor.length),
		"compression": compression, "exposure": h.exposure, "colorCorrection": h.correction,
		"primaries": h.primaries, "pixelAspect": h.pixelAspect, "preview": "reinhard-srgb",
	}}, nil
}
