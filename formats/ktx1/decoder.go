// Package ktx1 reads Khronos KTX 1.0 textures.
// For texture layout inspection and key/value edits, see
// [github.com/rabenauge/picsetgo/metadata/ktx].
package ktx1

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
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Magic is the complete identifier shared by KTX 1.x files.
const Magic = "\xabKTX 11\xbb\r\n\x1a\n"

// Decoder reads the base mipmap of a single 2D texture.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "ktx1" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "ktx1", Description: "Khronos KTX 1.0 textures with byte, packed 16-bit, BC1–BC7, ETC1/2, EAC, ASTC LDR, or PVRTC1/2 samples",
		Extensions: []string{".ktx"}, MimeTypes: []string{"image/ktx"}}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool { return bytes.HasPrefix(data, []byte(Magic)) }

// Decode reads the base mipmap and returns a *picsetgo.Image.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

// DecodeConfig reads only the 64-byte file header.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagereader.Header(r, 64)
	if err != nil {
		return image.Config{}, err
	}
	h, err := parseHeader(data)
	if err != nil {
		return image.Config{}, err
	}
	model := color.NRGBAModel
	if h.format.hdr() {
		model = color.NRGBA64Model
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: model}, nil
}

type header struct {
	order                           binary.ByteOrder
	width, height, levels, keyBytes int
	format                          pixelFormat
	typ, external, internal         uint32
}

func parseHeader(data []byte) (header, error) {
	var h header
	if len(data) < 64 {
		return h, fmt.Errorf("read KTX1 header: %w", io.ErrUnexpectedEOF)
	}
	if string(data[:12]) != Magic {
		return h, errors.New("invalid KTX1 identifier")
	}
	switch binary.LittleEndian.Uint32(data[12:]) {
	case 0x04030201:
		h.order = binary.LittleEndian
	case 0x01020304:
		h.order = binary.BigEndian
	default:
		return h, errors.New("invalid KTX1 endianness marker")
	}
	word := func(pos int) uint32 { return h.order.Uint32(data[pos:]) }
	if word(44) != 0 {
		return h, errors.New("unsupported KTX1 volume texture")
	}
	if word(48) != 0 {
		return h, errors.New("unsupported KTX1 texture array")
	}
	if word(52) == 6 {
		return h, errors.New("unsupported KTX1 cubemap")
	}
	if word(52) != 1 {
		return h, fmt.Errorf("invalid KTX1 face count %d", word(52))
	}
	if word(40) == 0 {
		return h, errors.New("unsupported KTX1 one-dimensional texture")
	}
	h.width, h.height = int(word(36)), int(word(40))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	h.typ, h.external, h.internal = word(16), word(24), word(28)
	var err error
	h.format, err = lookupFormat(h.typ, word(20), h.external, h.internal, word(32))
	if err != nil {
		return h, err
	}
	if h.format.pvFormat != 0 && !h.format.pvFormat.ValidDimensions(h.width, h.height) {
		return h, errors.New("KTX1 PVRTC1 dimensions must be powers of two")
	}
	if word(56) > uint32(bits.Len(uint(max(h.width, h.height)))) {
		return h, fmt.Errorf("invalid KTX1 mipmap count %d for %dx%d", word(56), h.width, h.height)
	}
	h.levels = int(max(word(56), 1))
	if word(60) > imagelimit.MaxBytes-64 {
		return h, imagelimit.ErrInputTooLarge
	}
	h.keyBytes = int(word(60))
	if h.keyBytes%4 != 0 {
		return h, errors.New("unaligned KTX1 key/value section")
	}
	return h, nil
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	if h.keyBytes > len(data)-64 {
		return nil, errors.New("truncated KTX1 key/value section")
	}
	orient, err := orientation(data[64:64+h.keyBytes], h.order)
	if err != nil {
		return nil, err
	}
	data = data[64+h.keyBytes:]
	var base []byte
	for i := range h.levels {
		if len(data) < 4 {
			return nil, fmt.Errorf("missing KTX1 mipmap %d size", i)
		}
		size := h.order.Uint32(data)
		data = data[4:]
		stride, rows := h.format.layout(max(1, h.width>>i), max(1, h.height>>i))
		if int64(size) != int64(stride)*int64(rows) {
			return nil, fmt.Errorf("invalid KTX1 mipmap %d byte length %d", i, size)
		}
		if uint64(size) > uint64(len(data)) {
			return nil, fmt.Errorf("truncated KTX1 mipmap %d", i)
		}
		if i == 0 {
			base = data[:size]
		}
		// All supported formats have 4-byte aligned rows or whole compressed blocks.
		data = data[size:]
	}
	result, err := h.decodePixels(base, orient)
	if err != nil {
		return nil, err
	}
	img := &picsetgo.Image{Image: result, Format: "ktx1", Meta: map[string]any{
		"width": h.width, "height": h.height, "mipmapCount": h.levels, "mipmapLevel": 0,
		"glInternalFormat": h.internal, "glFormat": h.external, "orientation": orient, "sRGB": h.format.srgb,
	}}
	if h.format.mobile != 0 {
		img.Meta["pixelFormat"] = h.format.mobile.String()
	}
	if h.levels > 1 {
		img.Warnings = append(img.Warnings, fmt.Sprintf("KTX1 contains %d mipmap levels. Using the base mipmap.", h.levels))
	}
	if h.format.hdr() {
		img.Warnings = append(img.Warnings, "KTX1 BC6H image.Image output is an SDR preview. Native HDR samples are available in *ktx1.FloatImage.")
	}
	return img, nil
}

func orientation(keys []byte, order binary.ByteOrder) (string, error) {
	orient := "S=r,T=d"
	for len(keys) > 0 {
		if len(keys) < 4 {
			return "", errors.New("truncated KTX1 key/value header")
		}
		size := int64(order.Uint32(keys))
		padded := (size + 3) &^ 3
		keys = keys[4:]
		if size < 2 || padded > int64(len(keys)) {
			return "", errors.New("invalid KTX1 key/value length")
		}
		entry := keys[:size]
		for _, b := range keys[size:padded] {
			if b != 0 {
				return "", errors.New("invalid KTX1 key/value padding")
			}
		}
		keys = keys[padded:]
		key, value, found := bytes.Cut(entry, []byte{0})
		if len(key) == 0 || !found {
			return "", errors.New("invalid KTX1 metadata key")
		}
		if string(key) != "KTXorientation" {
			continue
		}
		value = bytes.TrimSuffix(value, []byte{0})
		if len(value) == 11 && (string(value[7:]) == ",R=i" || string(value[7:]) == ",R=o") {
			value = value[:7]
		}
		switch string(value) {
		case "S=r,T=d", "S=l,T=d", "S=r,T=u", "S=l,T=u":
			orient = string(value)
		default:
			return "", errors.New("invalid KTX1 orientation")
		}
	}
	return orient, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
