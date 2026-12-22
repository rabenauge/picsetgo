// Package radiance reads and writes Radiance RGBE and XYZE images.
// For header comment edits that preserve the pixel data, see
// [github.com/rabenauge/picsetgo/metadata/radiance].
package radiance

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/radiancefmt"
)

const mimeType = "image/vnd.radiance"

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "radiance" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: d.Format(), Description: "Radiance HDR (RGBE and XYZE)",
		Extensions: []string{".hdr", ".pic", ".rgbe", ".xyze"}, MimeTypes: []string{mimeType}}
}

func (Decoder) Match(data []byte) bool { return radiancefmt.MatchPicture(data) }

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
	return image.Config{ColorModel: color.NRGBA64Model, Width: h.Width, Height: h.Height}, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := readHeader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	raster := data[h.RasterOffset:]
	remaining, modes, err := radiancefmt.ReadScanlines(context.Background(), raster, h.Header, nil)
	if err != nil {
		return nil, err
	}
	img := &HDRImage{
		bounds: image.Rect(0, 0, h.Width, h.Height), header: h,
		pixels: make([]pixel, h.Width*h.Height), linearRGB: h.toLinearSRGB(),
	}
	if _, _, err := radiancefmt.ReadScanlines(context.Background(), raster, h.Header, img.pixels); err != nil {
		return nil, err
	}
	compression := "mixed"
	switch modes {
	case radiancefmt.FlatScanline:
		compression = "flat"
	case radiancefmt.OldRLE:
		compression = "old-rle"
	case radiancefmt.ComponentRLE:
		compression = "rle"
	}
	warnings := []string{"Radiance image.Image output is a Reinhard-tonemapped sRGB preview. Native HDR samples remain available."}
	if remaining != 0 {
		warnings = append(warnings, fmt.Sprintf("Radiance ignored %d bytes after the raster.", remaining))
	}
	mode := "rgbe"
	if h.Encoding == xyzeFormat {
		mode = "xyze"
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Warnings: warnings, Meta: map[string]any{
		"width": h.Width, "height": h.Height, "encoding": mode,
		"orientation": fmt.Sprintf("%s %d %s %d", h.Major.Tag, h.Major.Length, h.Minor.Tag, h.Minor.Length),
		"compression": compression, "exposure": h.exposure, "colorCorrection": h.correction,
		"primaries": h.primaries, "pixelAspect": h.pixelAspect, "preview": "reinhard-srgb",
	}}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
