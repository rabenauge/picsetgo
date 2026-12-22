// Package tex0 decodes standalone Wii BRRES TEX0 textures and their PLT0 palettes.
package tex0

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

const headerSize = 0x40

// ErrPaletteRequired indicates that an indexed TEX0 needs an external PLT0 palette.
var ErrPaletteRequired = errors.New("indexed TEX0 requires a companion PLT0 palette")

// Decoder reads the full-resolution image of a Wii TEX0 resource.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

// PaletteExtension names the optional same-stem palette file.
func (Decoder) PaletteExtension() string { return ".plt0" }

func (Decoder) Format() string { return "tex0" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "tex0", Description: "Wii BRRES TEX0 texture",
		Extensions: []string{".tex0"}, MimeTypes: []string{"image/x-nintendo-tex0"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool { return bytes.HasPrefix(data, []byte("TEX0")) }

type header struct {
	width, height, mipmaps, version int
	size, offset                    int
	format                          gxtexture.PixelFormat
}

// BRRES resources can be followed by a string table outside the declared size.
func resourceSize(data []byte, magic string) (int, error) {
	if len(data) < headerSize {
		return 0, io.ErrUnexpectedEOF
	}
	if string(data[:4]) != magic {
		return 0, fmt.Errorf("missing %s signature", magic)
	}
	size := binary.BigEndian.Uint32(data[4:])
	if size < headerSize {
		return 0, fmt.Errorf("invalid %s resource size %d", magic, size)
	}
	if size > imagelimit.MaxBytes {
		return 0, imagelimit.ErrInputTooLarge
	}
	return int(size), nil
}

func parseHeader(data []byte) (header, error) {
	var h header
	size, err := resourceSize(data, "TEX0")
	if err != nil {
		return h, err
	}
	be := binary.BigEndian
	version := be.Uint32(data[8:])
	// Version 2 moves the image-data offset and puts the source-path offset
	// before the dimensions. Versions 1 and 3 share the image field layout.
	offsetField, dimensions := 0x10, 0x1c
	switch version {
	case 1, 3:
	case 2:
		offsetField, dimensions = 0x14, 0x20
	default:
		return h, fmt.Errorf("unsupported TEX0 version %d", version)
	}
	offset := be.Uint32(data[offsetField:])
	if offset < headerSize || offset > uint32(size) {
		return h, errors.New("invalid TEX0 image offset")
	}
	h.version, h.size, h.offset = int(version), size, int(offset)
	h.width, h.height = int(be.Uint16(data[dimensions:])), int(be.Uint16(data[dimensions+2:]))
	h.format = gxtexture.PixelFormat(be.Uint32(data[dimensions+4:]))
	count := be.Uint32(data[dimensions+8:])
	if count == 0 || count > uint32(bits.Len(uint(max(h.width, h.height)))) {
		return h, errors.New("invalid TEX0 mipmap count")
	}
	h.mipmaps = int(count)
	remaining := h.size - h.offset
	width, height := h.width, h.height
	for level := range h.mipmaps {
		n, err := h.format.ByteSize(width, height)
		if err != nil {
			return h, err
		}
		if n > remaining {
			return h, fmt.Errorf("TEX0 mip level %d: %w", level, io.ErrUnexpectedEOF)
		}
		remaining -= n
		width, height = max(1, width/2), max(1, height/2)
	}
	return h, nil
}

func readPalette(data []byte, limit int) ([]color.NRGBA, gxtexture.PaletteFormat, error) {
	size, err := resourceSize(data, "PLT0")
	if err != nil {
		return nil, 0, err
	}
	be := binary.BigEndian
	if version := be.Uint32(data[8:]); version != 1 && version != 3 {
		return nil, 0, fmt.Errorf("unsupported PLT0 version %d", version)
	}
	if size > len(data) {
		return nil, 0, io.ErrUnexpectedEOF
	}
	offset := be.Uint32(data[0x10:])
	format := gxtexture.PaletteFormat(be.Uint32(data[0x18:]))
	count := int(be.Uint16(data[0x1c:]))
	if count == 0 || count > limit {
		return nil, 0, fmt.Errorf("invalid PLT0 palette count %d (maximum %d)", count, limit)
	}
	if offset < headerSize || int64(offset)+int64(count*2) > int64(size) {
		return nil, 0, errors.New("PLT0 palette outside resource")
	}
	colors, err := gxtexture.DecodePalette(format, data[int(offset):int(offset)+2*count])
	return colors, format, err
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) { return d.DecodeWithPalette(data, nil) }

// DecodeWithPalette decodes a TEX0 with a separate PLT0 resource for indexed pixels.
func (d Decoder) DecodeWithPalette(data, paletteData []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes || len(paletteData) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	if len(data) < h.size {
		return nil, io.ErrUnexpectedEOF
	}
	meta := map[string]any{
		"version": h.version, "width": h.width, "height": h.height,
		"pixelFormat": h.format.String(), "mipmapCount": h.mipmaps, "mipLevel": 0,
	}
	var palette []color.NRGBA
	if limit := h.format.PaletteLimit(); limit > 0 {
		if paletteData == nil {
			return nil, &picsetgo.CompanionRequiredError{Extension: d.PaletteExtension(), Kind: "palette", Err: ErrPaletteRequired}
		}
		var format gxtexture.PaletteFormat
		palette, format, err = readPalette(paletteData, limit)
		if err != nil {
			return nil, err
		}
		meta["paletteEntries"], meta["paletteFormat"] = len(palette), format.String()
	} else if paletteData != nil {
		return nil, errors.New("direct-color TEX0 does not use a palette")
	}
	pixels, err := gxtexture.DecodePixels(h.format, h.width, h.height, data[h.offset:h.size], palette)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: pixels, Format: "tex0", Meta: meta}, nil
}

// Decode reads the base image of a TEX0 texture.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeWithPalette reads the base image of an indexed TEX0 using its PLT0 palette.
func DecodeWithPalette(texture, palette io.Reader) (*picsetgo.Image, error) {
	data, err := imagelimit.ReadInput(texture)
	if err != nil {
		return nil, err
	}
	pal, err := imagelimit.ReadInput(palette)
	if err != nil {
		return nil, err
	}
	img, err := (Decoder{}).DecodeWithPalette(data, pal)
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: "tex0", Err: err}
	}
	return img, nil
}

// DecodeConfig reports the full-resolution dimensions without reading pixels or a palette.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagereader.Header(r, headerSize)
	if err != nil {
		return image.Config{}, err
	}
	h, err := parseHeader(data)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: color.NRGBAModel}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
