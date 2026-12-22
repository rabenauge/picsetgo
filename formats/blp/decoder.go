// Package blp reads Blizzard BLP1 and BLP2 textures.
package blp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/collectionindex"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Decoder imports the full-resolution image.
type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "blp" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(true), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: d.Format(), Description: "Blizzard BLP1 and BLP2 textures with mipmaps", Extensions: []string{".blp"}, MimeTypes: []string{"image/x-blp"}}
}
func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }
func (Decoder) MatchSignature(data []byte) bool {
	return len(data) >= 4 && (string(data[:4]) == magic1 || string(data[:4]) == magic2)
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error)       { return decodeBytes(data, 0) }
func (Decoder) DecodeReader(r io.Reader) (*picsetgo.Image, error) { return decodeReader(r, 0) }

// Decode reads the base mipmap and returns a *picsetgo.Image.
func Decode(r io.Reader) (image.Image, error) {
	img, err := DecodeMipLevel(r, 0)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeConfig inspects the fixed header and mipmap table without reading pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := readHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: color.NRGBAModel}, nil
}

// DecodeMipLevel reads the selected zero-based mipmap. Seekable inputs skip
// the payloads of other mipmaps. The caller owns the reader.
func DecodeMipLevel(r io.Reader, level int) (*picsetgo.Image, error) {
	img, err := decodeReader(r, level)
	if err != nil && !errors.Is(err, imagelimit.ErrInputTooLarge) {
		return nil, &picsetgo.DecodeError{Format: "blp", Err: err}
	}
	return img, err
}

func decodeReader(r io.Reader, level int) (*picsetgo.Image, error) {
	section, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	if section != nil {
		return decodeLevel(section, section.Size(), nil, level)
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return decodeBytes(data, level)
}
func decodeBytes(data []byte, level int) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	return decodeLevel(bytes.NewReader(data), int64(len(data)), data, level)
}

func decodeLevel(r io.ReaderAt, size int64, data []byte, level int) (*picsetgo.Image, error) {
	reader := io.NewSectionReader(r, 0, size)
	h, err := readHeader(reader)
	if err != nil {
		return nil, err
	}
	if level < 0 || level >= len(h.mips) || h.mips[level].size == 0 {
		return nil, fmt.Errorf("missing %s mipmap level %d", h.version, level)
	}

	// BLP1 has either a palette or a length-prefixed shared JPEG header.
	// BLP2 reserves a fixed 1024-byte field for the palette or JPEG tables.
	var aux region
	dataStart := h.minDataOffset()
	switch h.encoding {
	case "Paletted":
		aux = region{h.tableEnd, paletteBytes}
	case "JPEG":
		var length [4]byte
		if _, err := io.ReadFull(reader, length[:]); err != nil {
			return nil, err
		}
		aux = region{h.tableEnd + 4, int64(binary.LittleEndian.Uint32(length[:]))}
		if h.version == magic1 {
			dataStart = aux.offset + aux.size
		} else if aux.size > paletteBytes-4 {
			return nil, errors.New("BLP2 shared JPEG header exceeds reserved field")
		}
	}
	for i, m := range h.mips {
		if m.size != 0 && (m.offset < dataStart || m.offset+m.size > size) {
			return nil, fmt.Errorf("%s mipmap %d outside texture data", h.version, i)
		}
	}
	read := func(m region) ([]byte, error) {
		if m.size == 0 {
			return nil, nil
		}
		if data != nil {
			return data[m.offset : m.offset+m.size], nil
		}
		buf := make([]byte, int(m.size))
		_, err := r.ReadAt(buf, m.offset)
		return buf, err
	}
	tables, err := read(aux)
	if err != nil {
		return nil, err
	}
	w, height := max(1, h.width>>level), max(1, h.height>>level)
	m := h.mips[level]
	if h.encoding != "JPEG" {
		// Copy only the raster when the declared chunk includes extra padding.
		n, _ := rasterSize(h.encoding, w, height, h.alphaDepth)
		m.size = int64(n)
	}
	payload, err := read(m)
	if err != nil {
		return nil, err
	}
	var pixels *image.NRGBA
	if h.encoding == "JPEG" {
		pixels, err = decodeJPEG(tables, payload, w, height, h.alphaDepth)
	} else {
		pixels, err = decodeRaster(h.encoding, tables, payload, w, height, h.alphaDepth)
	}
	if err != nil {
		return nil, fmt.Errorf("decode %s mipmap %d: %w", h.version, level, err)
	}
	return &picsetgo.Image{Image: pixels, Format: "blp", Meta: map[string]any{
		"version": h.version, "pixelFormat": h.encoding, "width": w, "height": height, "alphaDepth": h.alphaDepth, "mipmapCount": h.mipCount, "mipmapLevel": level,
	}}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	h, err := readHeader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out []picsetgo.CollectionEntry
	for i, m := range h.mips {
		if m.size == 0 {
			continue
		}
		out = append(out, collectionindex.Level(i, max(1, h.width>>i), max(1, h.height>>i), func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			return decodeBytes(data, i)
		}))
	}
	return out, nil
}
