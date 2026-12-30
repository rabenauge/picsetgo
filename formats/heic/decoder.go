// Package heic registers a decoder for the primary image in HEIC files.
// Native decoding requires cgo, libheif and the libheif build tag.
// For pure Go inspection and editing of primary-item metadata, see
// [github.com/rabenauge/picsetgo/metadata/heif].
package heic

import (
	"errors"
	"image"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/heif"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "heic" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

// CanDecode reports whether this build includes the native HEIC decoder.
func (Decoder) CanDecode() bool { return heif.Enabled }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "heic",
		Description: "HEIC/HEIF primary image (libheif)",
		Extensions:  []string{".heic", ".heif"},
		MimeTypes:   []string{"image/heic", "image/heif"},
	}
}

func (Decoder) Match(data []byte) bool { return heif.Detect(data) == "heic" }

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a HEIC image")
	}
	return heif.Decode(data, d.Format())
}

// DecodeOptions tightens HEIC geometry and libheif-managed allocation limits.
// Zero values retain defaults. Codec-private workspace is not bounded by this API.
// An explicit MaxMemoryBytes requires libheif >= 1.20; default Decode retains 1.16.
type DecodeOptions = heif.DecodeOptions

// DecodeConfig reads transformed primary-image metadata without raster decode.
func (d Decoder) DecodeConfig(data []byte, options *DecodeOptions) (image.Config, error) {
	if !d.Match(data) {
		return image.Config{}, errors.New("not a HEIC image")
	}
	var limits heif.DecodeOptions
	if options != nil {
		limits = *options
	}
	return heif.DecodeConfig(data, d.Format(), limits)
}

// DecodeWithOptions applies caller limits before native parsing and decoding.
func (d Decoder) DecodeWithOptions(data []byte, options *DecodeOptions) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a HEIC image")
	}
	var limits heif.DecodeOptions
	if options != nil {
		limits = *options
	}
	return heif.DecodeWithLimits(data, d.Format(), limits)
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return (Decoder{}).DecodeConfig(data, nil)
}

// ChecksRasterLimits allows a single native parse when libheif can
// enforce the caller's byte limit before decoding. Older versions need
// the generic configuration pass as well.
func (Decoder) ChecksRasterLimits() bool { return heif.NativeMemoryLimit }

func (d Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	// DecodeLimits budgets the returned raster on all supported versions.
	// libheif 1.20+ can also enforce this budget on its context.
	options := DecodeOptions{MaxWidth: l.MaxWidth, MaxHeight: l.MaxHeight, MaxPixels: l.MaxPixels}
	if heif.NativeMemoryLimit {
		options.MaxMemoryBytes = l.MaxDecodedBytes
	}
	return d.DecodeWithOptions(data, &options)
}
