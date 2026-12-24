// Package netpbm decodes PBM, PGM, PPM, PAM, PFM, and PHM images.
package netpbm

import (
	"bytes"
	"context"
	"errors"
	"image"
	"strings"

	"github.com/rabenauge/picsetgo"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "netpbm" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 32, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "netpbm",
		Description: "Netpbm PBM/PGM/PPM/PAM (P1–P7) and PFM/PHM",
		Extensions:  []string{".pbm", ".pgm", ".ppm", ".pam", ".pfm", ".phm"},
		MimeTypes:   []string{"image/x-portable-bitmap", "image/x-portable-graymap", "image/x-portable-pixmap", "image/x-portable-anymap"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

// MatchSignature gives supported NetPBM magic priority over heuristic formats.
// A truncated magic is still recognizable so decoding can report the error.
func (d Decoder) MatchSignature(data []byte) bool {
	return sampledMagic(data) && (len(data) == 2 || importSpace(data[2], floatMagic(data[1])))
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a NetPBM image")
	}
	if floatMagic(data[1]) {
		return decodeFloatMap(data)
	}
	input := bytes.NewReader(data)
	h, r, err := readImportHeader(input, false, nil)
	if err != nil {
		return nil, err
	}

	// The header reader may have prefetched raster bytes.
	body := data[len(data)-input.Len()-r.Buffered():]
	var img image.Image
	if h.ModeID == "plain" {
		img, err = decodePlainRaster(body, h)
	} else {
		img, err = decodeRawRaster(body, h)
	}
	if err != nil {
		return nil, err
	}
	format := strings.TrimPrefix(h.FormatID, "netpbm.")
	meta := map[string]any{"width": h.Width, "height": h.Height}
	if format == "pam" {
		meta["depth"], meta["maxval"], meta["tupltype"] = h.Channels, h.MaxSampleValue, h.pamTuple
	} else {
		meta["type"], meta["variant"] = format, h.magic
		if format != "pbm" {
			meta["maxval"] = h.MaxSampleValue
		}
	}
	return &picsetgo.Image{Image: img, Format: format, Meta: meta}, nil
}

func decodeFloatMap(data []byte) (*picsetgo.Image, error) {
	samples, err := DecodeSamplesContext(context.Background(), data, PreviewOptions{})
	if err != nil {
		return nil, err
	}
	h := samples.Header
	format := strings.TrimPrefix(h.FormatID, "netpbm.")
	img := &picsetgo.Image{
		Image: samples.Preview, Format: format,
		Meta: map[string]any{
			"width": h.Width, "height": h.Height, "type": format, "variant": h.magic,
			"scaleFactor": h.ScaleFactor, "byteOrder": h.ByteOrder,
			"channels": h.Channels, "sampleType": h.SampleType, "bitDepth": h.sampleSize() * 8,
			"preview": "reinhard-srgb",
		},
	}
	if len(samples.Comments) > 0 {
		img.Meta["comments"] = samples.Comments
	}
	for _, warning := range samples.Warnings {
		img.Warnings = append(img.Warnings, warning.Message)
	}
	return img, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
