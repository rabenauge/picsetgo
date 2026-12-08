package pvr

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/ddsbptc"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/pvrtc"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

// BC6HImage retains a PowerVR BC6H surface's native RGB binary16 samples.
// Its image.Image view is a tone-mapped SDR preview.
type BC6HImage = texturebc.FloatImage

const powerBC6H = 14

type powerHeader struct {
	id                                      uint64
	channelType                             uint32
	model                                   color.Model
	wide, packed                            bool
	order                                   binary.ByteOrder
	width, height, mips, metadata, baseSize int
	name, bc                                string
	pvFormat                                pvrtc.Format
	mobile                                  texturemobile.Format
	opaque, premultiplied, srgb             bool
	channels                                [4]byte
	widths                                  [4]byte
	bytesPerPixel                           int
}

// PVR v3 enumerates the fourteen 2D ASTC footprints in Vulkan order.
func powerMobileFormat(id uint64, channelType uint32) (texturemobile.Format, error) {
	var f texturemobile.Format
	switch {
	case id == 6:
		f = texturemobile.ETC1
	case id == 22:
		f = texturemobile.ETC2RGB
	case id == 23:
		f = texturemobile.ETC2RGBA
	case id == 24:
		f = texturemobile.ETC2A1
	case id == 25 || id == 26:
		f = texturemobile.EACR
		if id == 26 {
			f = texturemobile.EACRG
		}
		switch channelType {
		case 0, 4, 8:
			return f, nil
		case 1, 5, 9:
			if id == 25 {
				return texturemobile.EACRSigned, nil
			}
			return texturemobile.EACRGSigned, nil
		}
	case id >= 27 && id <= 40:
		f = texturemobile.ASTC4x4 + texturemobile.Format(id-27)
	default:
		return 0, nil
	}
	if channelType != 0 && channelType != 4 && channelType != 8 {
		return 0, fmt.Errorf("unsupported PowerVR channel type %d for %s", channelType, f)
	}
	return f, nil
}

func readPower(b []byte) (powerHeader, error) {
	var h powerHeader
	if len(b) < 52 {
		return h, io.ErrUnexpectedEOF
	}
	h.order = binary.LittleEndian
	if b[0] == 3 {
		h.order = binary.BigEndian
	}
	word := func(n int) uint32 { return h.order.Uint32(b[n:]) }
	h.height, h.width = int(word(24)), int(word(28))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	if word(32) != 1 || word(36) != 1 || word(40) != 1 {
		return h, errors.New("PowerVR import requires one 2D surface")
	}
	if word(44) == 0 || word(44) > uint32(bits.Len(uint(max(h.width, h.height)))) {
		return h, errors.New("invalid PowerVR mip count")
	}
	if word(48) > imagelimit.MaxBytes-52 {
		return h, imagelimit.ErrInputTooLarge
	}
	h.mips, h.metadata = int(word(44)), int(word(48))
	if word(4)&^uint32(2) != 0 || word(16) > 1 {
		return h, errors.New("unsupported PowerVR flags or color space")
	}
	h.premultiplied, h.srgb = word(4)&2 != 0, word(16) == 1
	id := h.order.Uint64(b[8:])
	channelType := word(20)
	h.id, h.channelType, h.model = id, channelType, color.NRGBAModel
	if id>>32 != 0 {
		if byte(id>>32) > 8 || channelType == 12 || channelType == 13 {
			var err error
			h.bytesPerPixel, h.name, h.model, err = widePowerConfig(id, channelType)
			if err != nil {
				return h, err
			}
			if channelType == powerUNorm16 {
				if _, err := imagelimit.Bytes(h.width, h.height, 8); err != nil {
					return h, err
				}
			}
			h.baseSize, err = imagelimit.Bytes(h.width, h.height, h.bytesPerPixel)
			h.wide = true
			return h, err
		}
		if channelType != 0 && channelType != 4 && channelType != 8 {
			return h, fmt.Errorf("unsupported PowerVR channel type %d", channelType)
		}
		bitCount := 0
		for i := range 4 {
			ch, n := byte(id>>(8*i)), byte(id>>(32+8*i))
			if ch == 0 && n == 0 {
				continue
			}
			if !strings.ContainsRune("rgbalx", rune(ch)) || n == 0 || n > 8 {
				return h, fmt.Errorf("unsupported PowerVR channel %q with %d bits", ch, n)
			}
			h.channels[i], h.widths[i] = ch, n
			h.packed = h.packed || n != 8
			bitCount += int(n)
			h.name += fmt.Sprintf("%c%d", ch, n)
		}
		if bitCount == 0 || bitCount%8 != 0 {
			return h, errors.New("unsupported PowerVR pixel width")
		}
		h.bytesPerPixel = bitCount / 8
		h.baseSize = h.width * h.height * h.bytesPerPixel
		return h, nil
	}
	if id <= 5 {
		switch id {
		case 0, 1:
			h.pvFormat = pvrtc.V1_2BPP
		case 2, 3:
			h.pvFormat = pvrtc.V1_4BPP
		case 4:
			h.pvFormat = pvrtc.V2_2BPP
		case 5:
			h.pvFormat = pvrtc.V2_4BPP
		}
		if !h.pvFormat.ValidDimensions(h.width, h.height) {
			return h, errors.New("PVRTC1 dimensions must be powers of two")
		}
		h.name = h.pvFormat.String()
		h.opaque = id == 0 || id == 2
		cols, rows := h.pvFormat.WordGrid(h.width, h.height)
		h.baseSize = 8 * cols * rows
		return h, nil
	}
	mobile, err := powerMobileFormat(id, channelType)
	if err != nil {
		return h, err
	}
	if mobile != 0 {
		h.mobile, h.name = mobile, mobile.String()
		h.baseSize = mobile.DataSize(h.width, h.height)
		return h, nil
	}
	if id == powerBC6H {
		if h.srgb {
			return h, errors.New("PowerVR BC6H requires a linear color space")
		}
		switch channelType {
		case powerFloat:
			h.name = "BC6H_SF16"
		case 13: // UnsignedFloat
			h.name = "BC6H_UF16"
		default:
			return h, fmt.Errorf("unsupported channel type %d for BC6H", channelType)
		}
		if _, err := imagelimit.Bytes(h.width, h.height, 6); err != nil {
			return h, err
		}
		h.model = color.NRGBA64Model
		h.baseSize = ((h.width + 3) / 4) * ((h.height + 3) / 4) * 16
		return h, nil
	}
	blocks := map[uint64]string{7: "DXT1", 8: "DXT3", 9: "DXT3", 10: "DXT5", 11: "DXT5", 12: "BC4_UNORM", 13: "BC5_UNORM", 15: "BC7"}
	h.bc = blocks[id]
	if h.bc == "" {
		return h, fmt.Errorf("unsupported PowerVR compressed format %d", id)
	}
	h.name = h.bc
	if id == 8 || id == 10 {
		h.name = fmt.Sprintf("DXT%d", id-6)
		h.premultiplied = true
	}
	// SDK writers can label BC1–5 using normalized integer channel types
	// (8/9) as well as normalized byte types (0/1).
	if (channelType == 1 || channelType == 9) && (id == 12 || id == 13) {
		h.bc = strings.Replace(h.bc, "UNORM", "SNORM", 1)
		h.name = h.bc
	} else if channelType != 0 && !(channelType == 8 && id <= 13) {
		return h, fmt.Errorf("unsupported channel type %d for %s", channelType, h.bc)
	}
	blockBytes := 16
	if id == 7 || id == 12 {
		blockBytes = 8
	}
	h.baseSize = ((h.width + 3) / 4) * ((h.height + 3) / 4) * blockBytes
	return h, nil
}

func (h powerHeader) decode(b []byte) (*picsetgo.Image, error) {
	offset := 52 + h.metadata
	if offset > len(b) || h.baseSize > len(b)-offset {
		return nil, io.ErrUnexpectedEOF
	}
	flipX, flipY := false, false
	for meta := b[52:offset]; len(meta) > 0; {
		if len(meta) < 12 {
			return nil, errors.New("truncated PowerVR metadata header")
		}
		size := h.order.Uint32(meta[8:])
		if uint64(size) > uint64(len(meta)-12) {
			return nil, errors.New("PowerVR metadata exceeds its declared area")
		}
		if h.order.Uint32(meta) == 0x03525650 && h.order.Uint32(meta[4:]) == 3 {
			if size != 3 {
				return nil, errors.New("invalid PowerVR orientation metadata")
			}
			flipX, flipY = meta[12] != 0, meta[13] != 0
		}
		meta = meta[12+size:]
	}
	data := b[offset : offset+h.baseSize]
	var img image.Image
	var warnings []string
	if h.id == powerBC6H {
		img = h.decodeBC6H(data, flipX, flipY)
		warnings = append(warnings, "PowerVR BC6H image.Image output is an SDR preview. Native HDR samples are available in *pvr.BC6HImage.")
	} else if h.mobile != 0 {
		decoded, err := h.mobile.Decode(data, h.width, h.height, h.srgb)
		if err != nil {
			return nil, err
		}
		h.finishNRGBA(decoded, flipX, flipY)
		img = decoded
	} else if h.wide {
		var err error
		img, err = decodeWidePower(h, data, flipX, flipY)
		if err != nil {
			return nil, err
		}
	} else {
		img = h.decodeNRGBA(data, flipX, flipY)
	}
	return &picsetgo.Image{Format: "pvr", Image: img, Warnings: warnings, Meta: map[string]any{
		"version": 3, "width": h.width, "height": h.height, "pixelFormat": h.name, "mipmapCount": h.mips, "sRGB": h.srgb,
	}}, nil
}

func (h powerHeader) decodeBC6H(data []byte, flipX, flipY bool) *BC6HImage {
	out := &BC6HImage{Pix: make([]uint16, 3*h.width*h.height), Rect: image.Rect(0, 0, h.width, h.height)}
	var texels [16][4]uint16
	for y := 0; y < h.height; y += 4 {
		for x := 0; x < h.width; x += 4 {
			ddsbptc.DecodeBC6H(data[:16], h.channelType == powerFloat, &texels)
			data = data[16:]
			for by := range min(4, h.height-y) {
				for bx := range min(4, h.width-x) {
					dx, dy := widePosition(h, x+bx, y+by, flipX, flipY)
					copy(out.Pix[3*(dy*h.width+dx):], texels[4*by+bx][:3])
				}
			}
		}
	}
	return out
}

func (h powerHeader) decodeNRGBA(data []byte, flipX, flipY bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, h.width, h.height))
	switch {
	case h.pvFormat != 0:
		decodePVRTC(img, data, h.pvFormat, h.opaque)
	case h.bc != "":
		decode := texturebc.RGBADecoder(h.bc)
		var block [16][4]byte
		size := h.baseSize / (((h.width + 3) / 4) * ((h.height + 3) / 4))
		for y := 0; y < h.height; y += 4 {
			for x := 0; x < h.width; x += 4 {
				decode(data[:size], &block)
				data = data[size:]
				for dy := range min(4, h.height-y) {
					width := min(4, h.width-x)
					row := img.Pix[(y+dy)*img.Stride+x*4:][:width*4]
					for dx := range width {
						copy(row[dx*4:dx*4+4], block[4*dy+dx][:])
					}
				}
			}
		}
	case h.channels == [4]byte{'r', 'g', 'b', 'a'} && !h.packed:
		copy(img.Pix, data)
	default:
		for i := 0; i < len(img.Pix); i += 4 {
			p := h.unpack(data[:h.bytesPerPixel])
			copy(img.Pix[i:], p[:])
			data = data[h.bytesPerPixel:]
		}
	}
	h.finishNRGBA(img, flipX, flipY)
	return img
}

func (h powerHeader) finishNRGBA(img *image.NRGBA, flipX, flipY bool) {
	if h.premultiplied {
		for i := 0; i < len(img.Pix); i += 4 {
			p := texturebc.Unpremultiply8([4]byte(img.Pix[i:i+4]), h.srgb)
			copy(img.Pix[i:], p[:])
		}
	}
	rasterconvert.FlipNRGBA(img, flipX, flipY)
}

func (h powerHeader) unpack(src []byte) [4]byte {
	// Byte channels appear in their declared order; packed fields begin at the
	// least significant bit of the enclosing integer.
	var word uint32
	for i, v := range src {
		pos := i
		if h.order == binary.BigEndian && h.packed {
			pos = len(src) - 1 - i
		}
		word |= uint32(v) << (8 * pos)
	}
	p := [4]byte{0, 0, 0, 255}
	for i, ch := range h.channels {
		n := h.widths[i]
		if n == 0 {
			continue
		}
		mask := uint32(1)<<n - 1
		v := byte(((word&mask)*255 + mask/2) / mask)
		word >>= n
		switch ch {
		case 'r':
			p[0] = v
		case 'g':
			p[1] = v
		case 'b':
			p[2] = v
		case 'a':
			p[3] = v
		case 'l':
			p[0], p[1], p[2] = v, v, v
		}
	}
	return p
}
