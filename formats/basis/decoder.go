// Package basis decodes standalone Basis Universal ETC1S and UASTC LDR 4×4 textures.
package basis

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/basiscodec"
	"github.com/rabenauge/picsetgo/internal/collectionindex"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// Magic includes the version and header size to distinguish Basis from files
// with the same two leading ASCII characters.
const Magic = "sB\x13\x00\x4d\x00"

type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "basis" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(true), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "basis", Description: "Basis Universal ETC1S and UASTC LDR 4x4 textures", Extensions: []string{".basis"}}
}
func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }
func (Decoder) MatchSignature(b []byte) bool {
	return len(b) >= len(Magic) && string(b[:len(Magic)]) == Magic
}

func (Decoder) Decode(b []byte) (*picsetgo.Image, error) { return decodeMip(b, 0) }
func Decode(r io.Reader) (image.Image, error)            { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig inspects the header and the base level's descriptor.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, headerSize)
	if err != nil {
		return image.Config{}, err
	}
	h, err := parseHeader(b)
	if err != nil {
		return image.Config{}, err
	}
	if _, err := io.CopyN(io.Discard, r, int64(h.descriptors.off-headerSize)); err != nil {
		return image.Config{}, err
	}
	b, err = imagereader.Header(r, sliceSize)
	if err != nil {
		return image.Config{}, err
	}
	d, err := h.slice(b, 0)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: d.width, Height: d.height, ColorModel: color.NRGBAModel}, nil
}

// DecodeMipLevel decodes the selected mipmap of a single 2D texture.
// Level zero is the largest image.
func DecodeMipLevel(r io.Reader, level int) (*picsetgo.Image, error) {
	b, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	img, err := decodeMip(b, level)
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: "basis", Err: err}
	}
	return img, nil
}

func decodeMip(b []byte, level int) (*picsetgo.Image, error) {
	if len(b) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(b)
	if err != nil {
		return nil, err
	}
	if level < 0 || level >= h.levels {
		return nil, fmt.Errorf("Basis mipmap level %d out of range (file has %d levels)", level, h.levels)
	}
	if len(b) != int(h.size) {
		return nil, errors.New("invalid Basis file length")
	}
	descs, err := h.readSlices(b)
	if err != nil {
		return nil, err
	}
	if checksum(b[headerSize:]) != h.checksum {
		return nil, errors.New("invalid Basis data checksum")
	}
	d := descs[level*h.planes]
	var img *image.NRGBA
	codec := "UASTC"
	if h.codec == 0 {
		var alpha []byte
		if h.planes == 2 {
			alpha = descs[level*2+1].data.bytes(b)
		}
		codec = "ETC1S"
		img, err = basiscodec.DecodeETC1S(d.width, d.height, h.numEndpoints, h.numSelectors, h.endpoints.bytes(b), h.selectors.bytes(b), h.tables.bytes(b), d.data.bytes(b), alpha)
	} else {
		img, err = basiscodec.DecodeUASTC(d.width, d.height, d.data.bytes(b))
	}
	if err != nil {
		return nil, err
	}
	flipped := h.flags&flagFlipped != 0
	rasterconvert.FlipNRGBA(img, false, flipped)
	return &picsetgo.Image{Image: img, Format: "basis", Meta: map[string]any{
		"width": d.width, "height": d.height, "pixelFormat": codec, "mipmapLevel": level, "mipmapCount": h.levels,
		"hasAlpha": h.flags&flagAlpha != 0, "sRGB": h.flags&flagSRGB != 0, "yFlipped": flipped,
	}}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	if len(data) != int(h.size) {
		return nil, errors.New("invalid Basis file length")
	}
	descs, err := h.readSlices(data)
	if err != nil {
		return nil, err
	}
	var out []picsetgo.CollectionEntry
	for i := range h.levels {
		m := descs[i*h.planes]
		out = append(out, collectionindex.Level(i, m.width, m.height, func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			return decodeMip(data, i)
		}))
	}
	return out, nil
}
