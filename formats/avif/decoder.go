// Package avif registers a primary-image decoder and still-image encoder for
// AVIF using github.com/gen2brain/gav1d without native dependencies.
// For primary-item metadata edits that preserve the image, see
// [github.com/rabenauge/picsetgo/metadata/heif].
package avif

import (
	"bytes"
	"errors"
	"image"

	gavif "github.com/gen2brain/gav1d/avif"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/heif"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "avif" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 12, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "avif",
		Description: "AVIF primary image (gav1d)",
		Extensions:  []string{".avif"},
		MimeTypes:   []string{"image/avif"},
	}
}

func (Decoder) Match(data []byte) bool { return heif.Detect(data) == "avif" }

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeWithOptions(data, nil)
}

// DecodeWithOptions bounds coded frames and output rasters using the standard
// gav1d backend. It does not bound aggregate decoder workspace or process RSS.
func (d Decoder) DecodeWithOptions(data []byte, options *DecodeOptions) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not an AVIF image")
	}
	limits, err := options.normalized()
	if err != nil {
		return nil, err
	}
	config, err := d.DecodeConfig(data, options)
	if err != nil {
		return nil, err
	}
	if err := limits.rasterBytes(config.Width, config.Height); err != nil {
		return nil, err
	}
	associated, err := premultipliedAlpha(data)
	if err != nil {
		return nil, err
	}
	img, err := gavif.Decode(bytes.NewReader(data), gavif.Options{
		AutoRotate:     true,
		FrameSizeLimit: min(limits.MaxPixels, limits.MaxDecodedBytes/8),
	})
	if err != nil {
		return nil, err
	}
	if img == nil {
		return nil, errors.New("AVIF decoder returned no image")
	}
	if err := limits.rasterBytes(img.Bounds().Dx(), img.Bounds().Dy()); err != nil {
		return nil, err
	}
	if associated {
		straightenAlpha(img)
	}
	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta:   map[string]any{"width": img.Bounds().Dx(), "height": img.Bounds().Dy()},
	}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return (Decoder{}).DecodeConfig(data, nil)
}

// ChecksRasterLimits reports that DecodeLimited checks the coded raster
// budget before sending image data to the AV1 decoder.
func (Decoder) ChecksRasterLimits() bool { return true }

func (d Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return d.DecodeWithOptions(data, &DecodeOptions{MaxWidth: l.MaxWidth, MaxHeight: l.MaxHeight, MaxPixels: l.MaxPixels, MaxDecodedBytes: l.MaxDecodedBytes})
}
