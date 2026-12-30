// Package png registers a decoder for Portable Network Graphics images.
// PicSetGo includes a PNG encoder by default. To edit text, physical
// dimensions, EXIF or XMP while preserving image data, see
// [github.com/rabenauge/picsetgo/metadata/png].
package png

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/collectionindex"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/pngimage"
	playback "github.com/rabenauge/picsetgo/metadata/png"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "png" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "png", Description: "Portable Network Graphics",
		Extensions: []string{".png", ".apng"}, MimeTypes: []string{"image/png", "image/apng"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n"))
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	img, err := pngimage.Decode(data)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: map[string]any{
		"width": img.Bounds().Dx(), "height": img.Bounds().Dy(),
	}}, nil
}

// Preview keeps only the scanlines needed to filter and scale RGB8 and RGBA8.
func (d Decoder) Preview(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	if !o.FullSize && pngimage.FitsHeader(data) {
		w, h := int(binary.BigEndian.Uint32(data[16:])), int(binary.BigEndian.Uint32(data[20:]))
		if err := o.Limits().CheckRaster(w, h, 4); err != nil {
			return nil, err
		}
		pixels, err := pngimage.Preview(ctx, data, image.Pt(o.MaxWidth, o.MaxHeight))
		if err != nil {
			return nil, err
		}
		if pixels != nil {
			return &picsetgo.Image{Image: pixels, Format: d.Format(), Meta: map[string]any{"width": w, "height": h}}, nil
		}
	}
	return d.Decode(data)
}

// Decode reads the default image with its original pixel precision and transparency.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reports the image dimensions and color model.
func DecodeConfig(r io.Reader) (image.Config, error) { return pngimage.DecodeConfig(r) }

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return png.DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	a, frame, poster, err := playback.FrameIndex(data)
	if err != nil || a == nil {
		return nil, err
	}
	return collectionindex.Frames(d.Format(), a, poster, data[24] == 16, func(i int, l picsetgo.DecodeLimits) (image.Image, error) {
		return pngimage.Decode(frame(i))
	}), nil
}

// DecodeAnimation implements picsetgo.DecodeAnimation. A nil image selects
// the standard still decoder when the file has no animation control.
func (d Decoder) DecodeAnimation(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	a, frame, _, err := playback.FrameIndex(data)
	if err != nil || a == nil {
		return nil, err
	}
	return collectionindex.DecodeAnimation(d.Format(), a, data[24] == 16, l, func(i int, _ picsetgo.DecodeLimits) (image.Image, error) { return pngimage.Decode(frame(i)) })
}
