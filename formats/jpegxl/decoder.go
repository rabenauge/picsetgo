// Package jpegxl decodes the first displayed image of a JPEG XL file.
// For EXIF and XMP edits that preserve the codestream, see
// [github.com/rabenauge/picsetgo/metadata/jpegxl].
package jpegxl

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/gojxl/jxl"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// ErrLimit reports that JPEG XL dimensions or decoder buffers exceed the
// decoding budget. Oversized encoded input returns picsetgo.ErrInputTooLarge.
var ErrLimit = jxl.ErrLimit

// Decoder implements Picsetgo's JPEG XL decoder.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "jpegxl" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "JPEG XL image (first displayed frame)",
		Extensions:  []string{".jxl"},
		MimeTypes:   []string{"image/jxl"},
	}
}

func (Decoder) Match(data []byte) bool { return jxl.IsJXL(data) }

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

// Decode reads the first displayed JPEG XL frame and returns it as a
// *picsetgo.Image. The caller owns the reader.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

func decoderLimits() jxl.Limits {
	return jxl.Limits{MaxPixels: imagelimit.MaxPixels, MaxBytes: imagelimit.MaxBytes, MaxFrames: 64}
}

func checkHeader(h *jxl.ImageHeader) error { return decoderLimits().CheckImage(h) }

func (d Decoder) Decode(data []byte) (_ *picsetgo.Image, err error) {
	return d.decode(data, decoderLimits())
}

func (d Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	limits := decoderLimits()
	if l.MaxPixels > 0 {
		limits.MaxPixels = min(limits.MaxPixels, uint64(l.MaxPixels))
	}
	if l.MaxDecodedBytes > 0 {
		limits.MaxBytes = min(limits.MaxBytes, uint64(l.MaxDecodedBytes))
	}
	img, err := d.decode(data, limits)
	if errors.Is(err, ErrLimit) {
		return nil, errors.Join(picsetgo.ErrDecodeLimit, err)
	}
	return img, err
}

func (d Decoder) decode(data []byte, limits jxl.Limits) (_ *picsetgo.Image, err error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("%w: %v", jxl.ErrInvalid, recovered)
		}
	}()

	decoder, err := jxl.NewDecoder(data, limits)
	if err != nil {
		return nil, err
	}
	header := decoder.Header
	alpha := header.AlphaChannel()
	associated := alpha >= 0 && header.ExtraChannels[alpha].AlphaAssociated
	// Converting associated samples between nonlinear transfer functions
	// would require unassociating before the transform and associating again.
	decoder.ForceSRGB = !associated && !header.BitDepth.Float
	frame, err := decoder.NextFrame()
	if err != nil {
		return nil, err
	}
	if frame == nil {
		return nil, fmt.Errorf("%w: no displayed frame", jxl.ErrInvalid)
	}
	img, err := rasterize(header, frame)
	if err != nil {
		return nil, err
	}

	meta := map[string]any{
		"width":               img.Bounds().Dx(),
		"height":              img.Bounds().Dy(),
		"bit_depth":           header.BitDepth.BitsPerSample,
		"float_samples":       header.BitDepth.Float,
		"orientation":         header.Orientation,
		"alpha":               alpha >= 0,
		"premultiplied_alpha": associated,
		"animated":            header.HaveAnimation,
		"color_encoding":      header.Colour.String(),
	}
	quantized := header.BitDepth.Float || header.BitDepth.BitsPerSample > 16
	if alpha >= 0 {
		depth := header.ExtraChannels[alpha].BitDepth
		meta["alpha_bit_depth"] = depth.BitsPerSample
		quantized = quantized || depth.Float || depth.BitsPerSample > 16
	}
	var warnings []string
	if profile := decoder.OutputICC(); len(profile) != 0 {
		meta["output_icc_bytes"] = len(profile)
		warnings = append(warnings, "JPEG XL output samples retain an ICC color space. The Go image does not carry its profile.")
	}
	if primaries, transfer, ok := decoder.OutputCICP(); ok {
		meta["output_color_primaries"], meta["output_transfer_characteristics"] = primaries, transfer
	}
	if quantized {
		warnings = append(warnings, "JPEG XL samples are quantized to a 16-bit integer image.")
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: meta, Warnings: warnings}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	cfg, err := DecodeConfig(bytes.NewReader(data))
	if errors.Is(err, ErrLimit) {
		err = errors.Join(picsetgo.ErrDecodeLimit, err)
	}
	return cfg, err
}
