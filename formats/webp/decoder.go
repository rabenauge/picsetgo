// Package webp registers a decoder and a lossless or lossy encoder for still and animated WebP images.
// For global EXIF and XMP edits in still or animated files, see
// [github.com/rabenauge/picsetgo/metadata/webp].
package webp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/collectionindex"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	fastvp8l "github.com/rabenauge/picsetgo/internal/vp8l"
	playback "github.com/rabenauge/picsetgo/metadata/webp"
	"golang.org/x/image/vp8l"
	stdwebp "golang.org/x/image/webp"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "webp" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(true), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "webp",
		Description: "WebP image or animation",
		Extensions:  []string{".webp"},
		MimeTypes:   []string{"image/webp"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

// simpleLossless returns a bounded VP8L stream only for a complete one-chunk
// RIFF. Leave extended headers, animation and malformed sizes to the parser.
func simpleLossless(data []byte) []byte {
	if len(data) < 25 || string(data[:4]) != "RIFF" || string(data[8:16]) != "WEBPVP8L" ||
		uint64(binary.LittleEndian.Uint32(data[4:])) != uint64(len(data)-8) {
		return nil
	}
	n := uint64(binary.LittleEndian.Uint32(data[16:]))
	if n+n%2 != uint64(len(data)-20) {
		return nil
	}
	return data[20 : 20+n]
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return d.decode(context.Background(), data, limits, image.Point{})
}

func (d Decoder) decode(ctx context.Context, data []byte, limits picsetgo.DecodeLimits, box image.Point) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a WebP image")
	}
	a, frame, err := playback.FrameIndex(data)
	if err != nil {
		return nil, err
	}
	if a != nil {
		return collectionindex.DecodeAnimation(d.Format(), a, false, limits, d.frameReader(frame))
	}
	config, err := d.ImageConfig(data)
	if err != nil {
		return nil, err
	}
	if err := imagelimit.Dimensions(config.Width, config.Height); err != nil {
		return nil, err
	}
	if err := limits.CheckRaster(config.Width, config.Height, 4); err != nil {
		return nil, err
	}
	if err := checkBlocks(data[12:], config, limits); err != nil {
		return nil, err
	}
	var img image.Image
	if payload := simpleLossless(data); payload != nil {
		// ImageConfig has already validated the five-byte VP8L header.
		if box.X > 0 && box.Y > 0 {
			img, err = fastvp8l.Preview(ctx, payload[5:], config.Width, config.Height, box)
		} else {
			img, err = fastvp8l.Decode(payload[5:], config.Width, config.Height)
		}
	} else {
		img, err = stdwebp.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta: map[string]any{
			"width":  config.Width,
			"height": config.Height,
		},
	}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	if payload := simpleLossless(data); payload != nil {
		return vp8l.DecodeConfig(bytes.NewReader(payload))
	}
	return stdwebp.DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }

// VP8X describes the canvas, not the pixel codec. Look through optional
// metadata to distinguish lossless VP8L from padded VP8 with a separate
// full-resolution alpha plane. The WebP reader validates chunk contents.
func checkBlocks(chunks []byte, cfg image.Config, limits picsetgo.DecodeLimits) error {
	var alpha int64
	for len(chunks) >= 8 {
		switch string(chunks[:4]) {
		case "VP8L":
			return nil
		case "ALPH":
			alpha = int64(cfg.Width) * int64(cfg.Height)
		case "VP8 ":
			// Each 16x16 macroblock has two 8x8 chroma blocks.
			blocks := int64((cfg.Width+15)/16) * int64((cfg.Height+15)/16)
			return limits.CheckBytes(blocks*384 + alpha)
		}
		size := int64(binary.LittleEndian.Uint32(chunks[4:]))
		next := 8 + size + size%2
		if next > int64(len(chunks)) {
			break
		}
		chunks = chunks[next:]
	}
	return nil
}

// Preview renders only the first displayed canvas of an animation.
func (d Decoder) Preview(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	entries, err := d.CollectionEntries(data)
	if err != nil {
		return nil, err
	}
	if len(entries) > 0 {
		return entries[0].Decode(o.Limits())
	}
	var box image.Point
	if !o.FullSize {
		box = image.Pt(o.MaxWidth, o.MaxHeight)
	}
	return d.decode(ctx, data, o.Limits(), box)
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	a, frame, err := playback.FrameIndex(data)
	if err != nil || a == nil {
		return nil, err
	}
	return collectionindex.Frames(d.Format(), a, false, false, d.frameReader(frame)), nil
}

func (d Decoder) frameReader(frame func(int) []byte) func(int, picsetgo.DecodeLimits) (image.Image, error) {
	return func(i int, l picsetgo.DecodeLimits) (image.Image, error) {
		img, err := d.DecodeLimited(frame(i), l)
		if err != nil {
			return nil, err
		}
		return img.Image, nil
	}
}
