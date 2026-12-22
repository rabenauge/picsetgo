// Package gvr reads Sega GVR textures for GameCube and Wii.
package gvr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

const (
	flagMipmaps  = 1
	flagExternal = 2
	flagInternal = 8
)

// Decoder reads the largest mip level of a standalone GVR texture.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

// PaletteExtension names the optional same-stem palette file.
func (Decoder) PaletteExtension() string { return ".gvp" }

func (Decoder) Format() string { return "gvr" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Sega GameCube/Wii GVR texture",
		Extensions: []string{".gvr"}, MimeTypes: []string{"image/x-sega-gvr"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	offset, err := gvrtOffset(data)
	return err == nil && len(data) >= offset+4 && string(data[offset:offset+4]) == "GVRT"
}

// Chunk lengths are little-endian even though GX texture fields are big-endian.
func gvrtOffset(data []byte) (int, error) {
	if len(data) < 4 {
		return 0, io.ErrUnexpectedEOF
	}
	switch string(data[:4]) {
	case "GVRT":
		return 0, nil
	case "GCIX", "GBIX":
		if len(data) < 8 {
			return 0, io.ErrUnexpectedEOF
		}
		size := binary.LittleEndian.Uint32(data[4:8])
		if size < 4 || size > imagelimit.MaxBytes-24 {
			return 0, errors.New("invalid GVR global index chunk length")
		}
		return int(size) + 8, nil
	default:
		return 0, errors.New("missing GVRT signature")
	}
}

type header struct {
	width, height                   int
	format                          gxtexture.PixelFormat
	paletteFormat                   gxtexture.PaletteFormat
	flags                           byte
	globalIndex                     uint32
	chunkStart, chunkEnd, dataStart int
	internalEntries                 int
}

func readHeader(r io.Reader) (header, error) {
	var h header
	chunk, err := imagereader.Header(r, 8)
	if err != nil {
		return h, err
	}
	h.chunkStart, err = gvrtOffset(chunk)
	if err != nil {
		return h, err
	}
	if h.chunkStart != 0 {
		index, err := imagereader.Header(r, 4)
		if err != nil {
			return h, err
		}
		h.globalIndex = binary.BigEndian.Uint32(index)
		if _, err := io.CopyN(io.Discard, r, int64(h.chunkStart-12)); err != nil {
			return h, err
		}
		chunk, err = imagereader.Header(r, 8)
		if err != nil {
			return h, err
		}
		if string(chunk[:4]) != "GVRT" {
			return h, errors.New("expected GVRT after global index")
		}
	}
	size := binary.LittleEndian.Uint32(chunk[4:])
	if size < 8 || size > uint32(imagelimit.MaxBytes-h.chunkStart-8) {
		return h, errors.New("invalid GVRT chunk length")
	}
	h.chunkEnd = h.chunkStart + 8 + int(size)
	fields, err := imagereader.Header(r, 8)
	if err != nil {
		return h, err
	}
	h.flags = fields[2] & 0xf
	h.paletteFormat = gxtexture.PaletteFormat(fields[2] >> 4)
	h.format = gxtexture.PixelFormat(fields[3])
	h.width = int(binary.BigEndian.Uint16(fields[4:6]))
	h.height = int(binary.BigEndian.Uint16(fields[6:8]))
	// GX also defines C14X2, but GVR supports only 4- and 8-bit indices.
	if h.format == gxtexture.C14X2 {
		return h, errors.New("unsupported GVR pixel format C14X2")
	}
	pixelSize, err := h.format.ByteSize(h.width, h.height)
	if err != nil {
		return h, err
	}
	if h.flags & ^byte(flagMipmaps|flagInternal|flagExternal) != 0 {
		return h, fmt.Errorf("unknown GVR data flags %#x", h.flags)
	}
	if entries := h.format.PaletteLimit(); entries != 0 {
		switch h.flags & (flagInternal | flagExternal) {
		case flagInternal:
			if h.paletteFormat > gxtexture.PaletteRGB5A3 {
				return h, fmt.Errorf("unsupported GVR palette format %s", h.paletteFormat)
			}
			h.internalEntries = entries
		case flagExternal:
			// A GVPL file supplies its own palette format.
		default:
			return h, errors.New("invalid GVR palette flags for indexed texture")
		}
	} else if h.flags&flagExternal != 0 {
		return h, errors.New("unexpected external palette flag on a direct-color GVR")
	}
	// Some direct-color GVRs set the internal palette bit without a palette.
	h.dataStart = h.chunkStart + 16 + 2*h.internalEntries
	if h.dataStart+pixelSize > h.chunkEnd {
		return h, errors.New("GVRT chunk is too short for its texture or palette")
	}
	return h, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeWithPalette(data, nil)
}

// DecodeWithPalette reads a texture and its external GVPL palette. For a
// multi-bank palette, the first bank supplies the colors.
func (d Decoder) DecodeWithPalette(data, gvp []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes || len(gvp) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := readHeader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if h.chunkEnd > len(data) {
		return nil, io.ErrUnexpectedEOF
	}
	meta := map[string]any{
		"width": h.width, "height": h.height, "pixelFormat": h.format.String(),
		"hasMipmaps": h.flags&flagMipmaps != 0, "mipLevel": 0,
	}
	if h.chunkStart != 0 {
		meta["globalIndex"] = h.globalIndex
	}
	var colors []color.NRGBA
	switch {
	case h.flags&flagExternal != 0:
		if len(gvp) == 0 {
			return nil, &picsetgo.CompanionRequiredError{Extension: d.PaletteExtension(), Kind: "palette", Err: errors.New("GVR texture requires an external GVP palette")}
		}
		colors, h.paletteFormat, err = externalPalette(gvp, h.format.PaletteLimit())
		meta["paletteSource"] = "external"
	case gvp != nil:
		return nil, errors.New("GVR texture does not use an external palette")
	case h.internalEntries != 0:
		colors, err = gxtexture.DecodePalette(h.paletteFormat, data[h.chunkStart+16:h.dataStart])
		meta["paletteSource"] = "internal"
	}
	if err != nil {
		return nil, err
	}
	if colors != nil {
		meta["paletteFormat"] = h.paletteFormat.String()
		meta["paletteEntries"] = len(colors)
	}
	pixels, err := gxtexture.DecodePixels(h.format, h.width, h.height, data[h.dataStart:h.chunkEnd], colors)
	if err != nil {
		return nil, err
	}
	if h.format == gxtexture.I4 || h.format == gxtexture.I8 {
		// GVR exports single-channel intensity as opaque grayscale.
		for i := 3; i < len(pixels.Pix); i += 4 {
			pixels.Pix[i] = 255
		}
	}
	return &picsetgo.Image{Image: pixels, Format: "gvr", Meta: meta}, nil
}

func externalPalette(data []byte, limit int) ([]color.NRGBA, gxtexture.PaletteFormat, error) {
	if len(data) < 16 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	if string(data[:4]) != "GVPL" {
		return nil, 0, errors.New("missing GVPL palette signature")
	}
	entries := int(binary.BigEndian.Uint16(data[14:16]))
	size := binary.LittleEndian.Uint32(data[4:8])
	if entries == 0 || size < uint32(8+2*entries) || size > uint32(len(data)-8) {
		return nil, 0, errors.New("invalid GVPL length or palette entry count")
	}
	format := gxtexture.PaletteFormat(data[9])
	colors, err := gxtexture.DecodePalette(format, data[16:16+2*min(limit, entries)])
	return colors, format, err
}

// Decode reads the base image of a GVR texture with direct or embedded colors.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeWithPalette reads a GVR texture and a separate GVPL palette.
func DecodeWithPalette(texture, palette io.Reader) (*picsetgo.Image, error) {
	data, err := imagelimit.ReadInput(texture)
	if err != nil {
		return nil, err
	}
	gvp, err := imagelimit.ReadInput(palette)
	if err != nil {
		return nil, err
	}
	return (Decoder{}).DecodeWithPalette(data, gvp)
}

// DecodeConfig reads texture dimensions without reading pixels or palette data.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := readHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: color.NRGBAModel}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
