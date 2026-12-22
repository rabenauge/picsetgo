// Package xvr decodes Sega Xbox and PC XVR textures.
package xvr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Magic identifies a Phantasy Star Online XVRT chunk.
const Magic = "XVRT"

// Decoder reads the full-resolution image of an XVR texture.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "xvr" }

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
		Format: d.Format(), Description: "Sega Xbox/PC XVR texture",
		Extensions: []string{".xvr"}, MimeTypes: []string{"image/x-sega-xvr"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	if len(data) >= 8 && isIndex(data[:4]) {
		size := binary.LittleEndian.Uint32(data[4:])
		if (size != 4 && size != 8) || len(data) < 8+int(size) {
			return false
		}
		data = data[8+size:]
	}
	return bytes.HasPrefix(data, []byte(Magic)) ||
		(len(data) >= 10 && string(data[:4]) == "PVRT" && isXboxLayout(data[9]))
}

func isIndex(tag []byte) bool { return string(tag) == "GBIX" || string(tag) == "GCIX" }

func isXboxLayout(layout byte) bool { return layout >= 0x70 && layout <= 0x7c }

type header struct {
	width, height                int
	format                       pixelFormat
	mips, swizzled, pvrt         bool
	hasIndex                     bool
	index                        uint32
	dataSize, bodySize, baseSize int
}

func readHeader(r io.Reader) (header, error) {
	var h header
	chunk, err := imagereader.Header(r, 8)
	if err != nil {
		return h, err
	}
	if isIndex(chunk[:4]) {
		size := binary.LittleEndian.Uint32(chunk[4:])
		if size != 4 && size != 8 {
			return h, errors.New("invalid XVR index chunk length")
		}
		index, err := imagereader.Header(r, int(size))
		if err != nil {
			return h, err
		}
		h.index, h.hasIndex = binary.LittleEndian.Uint32(index), true
		chunk, err = imagereader.Header(r, 8)
		if err != nil {
			return h, err
		}
	}
	chunkSize := binary.LittleEndian.Uint32(chunk[4:])
	if chunkSize > imagelimit.MaxBytes-8 {
		return h, imagelimit.ErrInputTooLarge
	}
	switch string(chunk[:4]) {
	case Magic:
		b, err := imagereader.Header(r, 56)
		if err != nil {
			return h, err
		}
		h.bodySize = int(chunkSize) - len(b)
		dataSize := binary.LittleEndian.Uint32(b[16:])
		if int64(dataSize) > int64(h.bodySize) {
			return h, errors.New("XVR pixel data exceeds chunk length")
		}
		h.dataSize = int(dataSize)
		id := binary.LittleEndian.Uint32(b[4:])
		h.format = xvrtFormats[id]
		if h.format == 0 {
			return h, fmt.Errorf("unsupported XVRT pixel format %#x", id)
		}
		h.index, h.hasIndex = binary.LittleEndian.Uint32(b[8:]), true
		h.width, h.height = int(binary.LittleEndian.Uint16(b[12:])), int(binary.LittleEndian.Uint16(b[14:]))
		h.mips = binary.LittleEndian.Uint32(b)&1 != 0
	case "PVRT":
		b, err := imagereader.Header(r, 8)
		if err != nil {
			return h, err
		}
		layout := b[1]
		if !isXboxLayout(layout) {
			return h, fmt.Errorf("unsupported Xbox PVRT layout %#x", layout)
		}
		h.pvrt = true
		h.width, h.height = int(binary.LittleEndian.Uint16(b[4:])), int(binary.LittleEndian.Uint16(b[6:]))
		h.bodySize = int(chunkSize) - len(b)
		h.dataSize = h.bodySize
		if layout < 0x73 {
			h.format = pvrtFormats[b[0]]
			if h.format == 0 {
				return h, fmt.Errorf("unsupported Xbox PVRT pixel format %#x", b[0])
			}
			h.swizzled = layout != 0x72
			h.mips = layout == 0x71
		} else {
			h.format = dxt1 + pixelFormat((layout-0x73)/2)
			h.mips = layout%2 == 0
		}
	default:
		return h, errors.New("invalid XVR signature")
	}
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	if h.swizzled && (h.width&(h.width-1) != 0 || h.height&(h.height-1) != 0) {
		return h, errors.New("swizzled XVR dimensions must be powers of two")
	}
	w, height := h.width, h.height
	if h.format.blockCompressed() {
		w, height = (w+3)/4, (height+3)/4
	}
	h.baseSize = w * height * formats[h.format].unit
	if h.dataSize < h.baseSize {
		return h, fmt.Errorf("XVR base level exceeds declared pixel data: %w", io.ErrUnexpectedEOF)
	}
	return h, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	r := bytes.NewReader(data)
	h, err := readHeader(r)
	if err != nil {
		return nil, err
	}
	pixels, err := h.basePixels(data[len(data)-r.Len():])
	if err != nil {
		return nil, err
	}
	img := h.decodePixels(pixels)
	meta := map[string]any{
		"width": h.width, "height": h.height, "pixelFormat": formats[h.format].name,
		"mipLevel": 0, "hasMipmaps": h.mips, "swizzled": h.swizzled,
	}
	if h.hasIndex {
		meta["globalIndex"] = h.index
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: meta}, nil
}

// Some Xbox PVRT files wrap the texels in a D3D texture resource header.
// Compact headers include a texture length. Sector-aligned resources begin
// 0x7e0 bytes after the PVRT fields.
func (h header) basePixels(body []byte) ([]byte, error) {
	if len(body) < h.bodySize {
		return nil, io.ErrUnexpectedEOF
	}
	if !h.pvrt || len(body) == h.baseSize || len(body) < 32 ||
		!bytes.Equal(body[:12], []byte{1, 0, 0x84, 0, 0, 0, 0, 0, 0, 0, 0, 0}) ||
		body[12]>>4 != 2 || body[14]&15 == 0 { // D3D dimension and mip count fields.
		return body[:h.baseSize], nil
	}
	offset := 0x7e0
	if binary.LittleEndian.Uint32(body[20:]) != 0 {
		offset = 32
	}
	// Writers either include the descriptor in the PVRT size or describe
	// only the following texture bytes, leaving the descriptor outside it.
	available := h.bodySize - offset
	if len(body)-offset == h.bodySize {
		available = h.bodySize
	}
	if offset == 32 {
		size := binary.LittleEndian.Uint32(body[28:])
		if int64(size) > int64(available) {
			return nil, io.ErrUnexpectedEOF
		}
		available = int(size)
	}
	if available < h.baseSize {
		return nil, io.ErrUnexpectedEOF
	}
	return body[offset : offset+h.baseSize], nil
}

// Decode reads the base image of an XVR texture.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads the XVR header and optional index chunk.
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
