// Package cameraraw extracts developed previews stored in camera RAW files.
// Pixels retain their stored orientation. No sensor processing is performed.
//
// [InspectMetadata] reports capture information and available previews
// without decoding pixels. The read-only [github.com/rabenauge/picsetgo/metadata/cameraraw]
// adapter exposes these details through the metadata registry.
package cameraraw

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo"
)

// ErrNoPreview indicates that the identified camera file has no usable embedded preview.
var ErrNoPreview = errors.New("camera RAW: no usable embedded preview")
var errUnknown = errors.New("unrecognized camera RAW container")

type Decoder struct{}

func (Decoder) Format() string { return "cameraraw" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(true),
	}
}

func (Decoder) SpecializesFormat() string { return "tiff" }
func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "cameraraw", Description: "Camera RAW Preview Import (embedded camera-rendered images)", Extensions: []string{".dng", ".cr2", ".nef", ".nrw", ".arw", ".pef", ".orf", ".rw2", ".srw", ".cr3", ".raf", ".rwl", ".sr2", ".srf", ".iiq", ".erf", ".mef"}}
}

func tiffPrefix(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	switch string(b[:4]) {
	case "II*\x00", "MM\x00*", "IIRO", "IIRS", "MMOR", "MMSR", "IIU\x00":
		return true
	}
	return false
}

func (Decoder) MatchReaderAtPrefix(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	// A small leading ISO box may be ftyp. The brand is confirmed before claiming it.
	return tiffPrefix(b) || string(b[:4]) == "FUJI" || binary.BigEndian.Uint32(b[:4]) <= 1<<20
}
func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }
func (d Decoder) MatchSignature(b []byte) bool {
	if len(b) < 8 || !d.MatchReaderAtPrefix(b) {
		return false
	}
	id, _ := Identify(context.Background(), bytes.NewReader(b), int64(len(b)))
	return id != ""
}

// Identify probes the container and camera directories without decoding a
// preview. An empty family means the input was not identified as camera RAW.
func Identify(ctx context.Context, r io.ReaderAt, size int64) (string, error) {
	s, err := newSource(ctx, r, size)
	if err != nil || size < 8 {
		return "", err
	}
	h, err := s.read(0, 4)
	if err != nil {
		return "", err
	}
	if tiffPrefix(h) {
		return identifyTIFF(s, "")
	}
	return identifyOther(s)
}

func (d Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	return DecodeContext(context.Background(), bytes.NewReader(b))
}

func (Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return decodeRequest(context.Background(), bytes.NewReader(data), "", request{limits: limits})
}

func (Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	s, err := newSource(context.Background(), r, size)
	if err != nil {
		return nil, true, err
	}
	doc, err := parse(s, "")
	if doc == nil {
		if fatalError(err) {
			return nil, true, err
		}
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	img, err := loadPreview(s, doc, request{})
	return img, true, err
}

func parse(s *source, hint string) (*document, error) {
	if s.size < 4 {
		return nil, nil
	}
	b, err := s.read(0, 4)
	if err != nil {
		return nil, err
	}
	if tiffPrefix(b) {
		return parseTIFF(s, hint)
	}
	id, err := identifyOther(s)
	if err != nil || id == "" {
		return nil, err
	}
	if hint != "" && hint != id {
		return nil, errUnknown
	}
	doc, err := parseOther(s, id)
	if doc == nil && err != nil {
		doc = &document{format: id}
	}
	return doc, err
}
func openDocument(ctx context.Context, r io.Reader, hint string) (*source, *document, error) {
	s, err := openSource(ctx, r)
	if err != nil {
		return nil, nil, err
	}
	doc, err := parse(s, hint)
	if err != nil {
		return nil, nil, err
	}
	if doc == nil {
		return nil, nil, errUnknown
	}
	if hint != "" && hint != doc.format {
		return nil, nil, errUnknown
	}
	return s, doc, nil
}

// Decode reads the largest usable embedded preview.
func Decode(r io.Reader) (image.Image, error) {
	img, err := DecodeContext(context.Background(), r)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeContext reads a preview, with cancellation checked between reads and candidates.
func DecodeContext(ctx context.Context, r io.Reader) (*picsetgo.Image, error) {
	return decodeRequest(ctx, r, "", request{})
}

// DecodeFormat supplies a known camera family for otherwise ambiguous layouts.
// A hint does not bypass container or rendered-image validation.
func DecodeFormat(ctx context.Context, r io.Reader, family string) (*picsetgo.Image, error) {
	family = strings.TrimPrefix(strings.ToLower(family), ".")
	if family == "" {
		return nil, fmt.Errorf("%w: missing camera family", errUnknown)
	}
	return decodeRequest(ctx, r, family, request{})
}
func decodeRequest(ctx context.Context, r io.Reader, hint string, q request) (*picsetgo.Image, error) {
	s, doc, err := openDocument(ctx, r, hint)
	if err != nil {
		return nil, err
	}
	return loadPreview(s, doc, q)
}

// DecodeThumbnail reads the smallest valid embedded preview.
func DecodeThumbnail(r io.Reader) (image.Image, error) {
	img, err := decodeRequest(context.Background(), r, "", request{small: true})
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeThumbnailSize reads the smallest stored preview covering the requested
// bounding box at fit-to-box scale, or the largest available smaller preview.
// It returns the stored raster without resampling.
func DecodeThumbnailSize(ctx context.Context, r io.Reader, w, h int) (*picsetgo.Image, error) {
	if w <= 0 || h <= 0 {
		return nil, errors.New("camera RAW: target size must be positive")
	}
	return decodeRequest(ctx, r, "", request{small: true, w: w, h: h})
}

// DecodeConfig reports the preferred preview's pixel configuration without decompressing it.
func DecodeConfig(r io.Reader) (image.Config, error) {
	s, doc, err := openDocument(context.Background(), r, "")
	if err != nil {
		return image.Config{}, err
	}
	choices, err := inspect(s, doc)
	if err != nil {
		return image.Config{}, err
	}
	sortChoices(choices, request{})
	return choices[0].config, nil
}

// DecodeMetadata reads container and preview fields without decompressing pixels.
// A recognized document with no preview can still supply capture metadata.
func DecodeMetadata(r io.Reader) (map[string]any, error) {
	return DecodeMetadataFormat(context.Background(), r, "")
}

// DecodeMetadataFormat reads metadata with an optional camera-family hint.
func DecodeMetadataFormat(ctx context.Context, r io.Reader, family string) (map[string]any, error) {
	doc, choices, err := inspectMetadata(ctx, r, family)
	if err != nil {
		return nil, err
	}
	if len(choices) > 0 {
		recordPreview(doc, choices[0])
	}
	return doc.meta, nil
}

// DecodeThumbnailFormat supports ambiguous families as well as automatically
// recognized files. A zero-by-zero target selects the smallest stored thumbnail.
func DecodeThumbnailFormat(ctx context.Context, r io.Reader, family string, w, h int) (*picsetgo.Image, error) {
	if w < 0 || h < 0 || (w == 0) != (h == 0) {
		return nil, errors.New("camera RAW: invalid thumbnail target")
	}
	return decodeRequest(ctx, r, strings.TrimPrefix(strings.ToLower(family), "."), request{small: true, w: w, h: h})
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

// PreviewSource selects a stored preview before allocating pixels.
func (Decoder) PreviewSource(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	return decodeRequest(ctx, bytes.NewReader(data), "", request{small: !o.FullSize, w: o.MaxWidth, h: o.MaxHeight, limits: o.Limits()})
}
