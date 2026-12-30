// Package icns reads and writes Apple Icon Image files.
package icns

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/icnsfile"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

const (
	magic      = "icns"
	headerSize = 8
)

// Decoder reads the largest supported rendition of an Apple icon family.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return magic }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      magic,
		Description: "Apple Icon Image",
		Extensions:  []string{".icns"},
		MimeTypes:   []string{"image/x-icns"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte(magic))
}

// Decode reads an ICNS icon family and returns the largest readable rendition.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reports the dimensions and color model of the selected rendition.
// It validates the selected pixel data so damaged renditions fall back to the
// same dimensions as Decode.
func DecodeConfig(r io.Reader) (image.Config, error) {
	img, err := Decode(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: img.ColorModel(), Width: img.Bounds().Dx(), Height: img.Bounds().Dy()}, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	candidates, masks, firstErr := icnsfile.Inspect(data)
	for _, item := range candidates {
		if item.Width == 0 || item.Height == 0 {
			break
		}
		if _, err := limits.RasterBytes(item.Config()); err != nil {
			return nil, err
		}
		pixels, err := decode(item, masks)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", item.Kind, err)
			}
			continue
		}
		bounds := pixels.Bounds()
		var warnings []string
		if firstErr != nil {
			warnings = append(warnings, fmt.Sprintf("ICNS rendition %v; using %s (%dx%d)", firstErr, item.Kind, bounds.Dx(), bounds.Dy()))
		}
		return &picsetgo.Image{Warnings: warnings,
			Image: pixels, Format: magic,
			Meta: map[string]any{"width": bounds.Dx(), "height": bounds.Dy(), "element": item.Kind},
		}, nil
	}
	if firstErr != nil {
		return nil, fmt.Errorf("no readable ICNS rendition: %w", firstErr)
	}
	return nil, errors.New("no supported ICNS rendition")
}

func decode(e icnsfile.Element, masks icnsfile.MaskSet) (image.Image, error) {
	switch e.Encoding {
	case icnsfile.EmbeddedPNG:
		return png.Decode(bytes.NewReader(e.Data))
	case icnsfile.EmbeddedJP2:
		return e.JP2.Decode(e.Data)
	case icnsfile.CompressedARGB:
		pix := image.NewNRGBA(image.Rect(0, 0, e.Width, e.Height))
		return pix, unpackChannels(pix.Pix, e.Data[4:], []int{3, 0, 1, 2})
	case icnsfile.LegacyRGB:
		return decodeRGB(e, masks)
	default:
		return decodeIndexed(e, masks)
	}
}

// ImageConfig reports the preferred header. Decode can fall back if its
// pixels are damaged. DecodeConfig retains its pixel-validated selection.
func (d Decoder) ImageConfig(data []byte) (image.Config, error) {
	candidates, _, err := icnsfile.Inspect(data)
	if len(candidates) == 0 {
		return image.Config{}, err
	}
	return candidates[0].Config(), nil
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	candidates, masks, err := icnsfile.Inspect(data)
	if len(candidates) == 0 {
		return nil, err
	}
	var entries []picsetgo.CollectionEntry
	for i, item := range candidates {
		if item.Width == 0 || item.Height == 0 {
			continue
		}
		info := picsetgo.EntryInfo{Kind: picsetgo.EntryIcon, SourceIndex: i, Width: item.Width, Height: item.Height, Name: item.Kind}
		entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			if _, err := l.RasterBytes(item.Config()); err != nil {
				return nil, err
			}
			pixels, err := decode(item, masks)
			if err != nil {
				return nil, err
			}
			return &picsetgo.Image{Image: pixels, Format: magic, Meta: map[string]any{"width": item.Width, "height": item.Height, "element": item.Kind}}, nil
		}})
	}
	return entries, nil
}
