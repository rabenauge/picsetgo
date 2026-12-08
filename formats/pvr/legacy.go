package pvr

import (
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
	"github.com/rabenauge/picsetgo/internal/pvrtc"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

const (
	legacyHeaderSize = 52
	legacyMagic      = 0x21525650
	legacyMipmaps    = 1 << 8
	legacyTwiddle    = 1 << 9
	legacyAlpha      = 1 << 15
	legacyFlip       = 1 << 16
)

func legacyMatch(b []byte) bool {
	if len(b) < 48 {
		return false
	}
	return (binary.LittleEndian.Uint32(b) == legacyHeaderSize && binary.LittleEndian.Uint32(b[44:]) == legacyMagic) ||
		(binary.BigEndian.Uint32(b) == legacyHeaderSize && binary.BigEndian.Uint32(b[44:]) == legacyMagic)
}

type legacyFormat struct {
	name string
	bpp  int
	// Fallback pixel masks in RGBA order when the header omits all four.
	masks [4]uint32
}

// The OpenGL enum differs from the earlier mobile graphics library enum.
var legacyFormats = map[byte]legacyFormat{
	0x00: {"ARGB4444", 16, [4]uint32{0x0f00, 0x00f0, 0x000f, 0xf000}},
	0x01: {"ARGB1555", 16, [4]uint32{0x7c00, 0x03e0, 0x001f, 0x8000}},
	0x02: {"RGB565", 16, [4]uint32{0xf800, 0x07e0, 0x001f, 0}},
	0x03: {"RGB555", 16, [4]uint32{0x7c00, 0x03e0, 0x001f, 0}},
	0x04: {"RGB888", 24, [4]uint32{0xff0000, 0xff00, 0xff, 0}},
	0x05: {"ARGB8888", 32, [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}},
	0x06: {"ARGB8332", 16, [4]uint32{0xe0, 0x1c, 3, 0xff00}},
	0x07: {"L8", 8, [4]uint32{0xff}},
	0x08: {"LA88", 16, [4]uint32{0xff, 0, 0, 0xff00}},
	0x10: {"RGBA4444", 16, [4]uint32{0xf000, 0x0f00, 0x00f0, 0x000f}},
	0x11: {"RGBA5551", 16, [4]uint32{0xf800, 0x07c0, 0x003e, 1}},
	0x12: {"RGBA8888", 32, [4]uint32{0xff, 0xff00, 0xff0000, 0xff000000}},
	0x13: {"RGB565", 16, [4]uint32{0xf800, 0x07e0, 0x001f, 0}},
	0x14: {"RGB555", 16, [4]uint32{0xf800, 0x07c0, 0x003e, 0}},
	0x15: {"RGB888", 24, [4]uint32{0xff, 0xff00, 0xff0000, 0}},
	0x16: {"L8", 8, [4]uint32{0xff}},
	0x17: {"LA88", 16, [4]uint32{0xff, 0, 0, 0xff00}},
	0x1a: {"BGRA8888", 32, [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}},
	0x1b: {"A8", 8, [4]uint32{0, 0, 0, 0xff}},
}

type legacyBlockFormat struct {
	name, codec         string
	blockBytes          int
	premultiplied, srgb bool
}

// These are the PVR SDK's legacy PixelFormat values, including its own
// numbering for DXGI formats.
var legacyBlocks = map[byte]legacyBlockFormat{
	0x20: {"DXT1", "DXT1", 8, false, false},
	0x21: {"DXT2", "DXT3", 16, true, false},
	0x22: {"DXT3", "DXT3", 16, false, false},
	0x23: {"DXT4", "DXT5", 16, true, false},
	0x24: {"DXT5", "DXT5", 16, false, false},
	0x80: {"BC1_UNORM", "DXT1", 8, false, false},
	0x81: {"BC1_UNORM_SRGB", "DXT1", 8, false, true},
	0x82: {"BC2_UNORM", "DXT3", 16, false, false},
	0x83: {"BC2_UNORM_SRGB", "DXT3", 16, false, true},
	0x84: {"BC3_UNORM", "DXT5", 16, false, false},
	0x85: {"BC3_UNORM_SRGB", "DXT5", 16, false, true},
	0x86: {"BC4_UNORM", "BC4_UNORM", 8, false, false},
	0x87: {"BC4_SNORM", "BC4_SNORM", 8, false, false},
	0x88: {"BC5_UNORM", "BC5_UNORM", 16, false, false},
	0x89: {"BC5_SNORM", "BC5_SNORM", 16, false, false},
}

type legacyHeader struct {
	order                             binary.ByteOrder
	width, height, mips, surfaceBytes int
	flags                             uint32
	format                            legacyFormat
	block                             legacyBlockFormat
	shifts                            [4]int
	pvFormat                          pvrtc.Format
	mobile                            texturemobile.Format
	opaque, luminance                 bool
}

func readLegacy(b []byte) (legacyHeader, error) {
	var h legacyHeader
	if len(b) < legacyHeaderSize {
		return h, io.ErrUnexpectedEOF
	}
	if !legacyMatch(b) {
		return h, errors.New("invalid PowerVR v2 signature")
	}
	h.order = binary.LittleEndian
	if b[0] == 0 {
		h.order = binary.BigEndian
	}
	word := func(n int) uint32 { return h.order.Uint32(b[n:]) }
	h.width, h.height = int(word(8)), int(word(4))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	h.flags = word(16)
	// Cube maps, volume textures, borders, and unknown layout flags need
	// more than a single 2D pixel surface.
	if word(48) > 1 || h.flags & ^uint32(0xff|legacyMipmaps|legacyTwiddle|0x400|0x2000|legacyAlpha|legacyFlip) != 0 {
		return h, errors.New("unsupported PowerVR v2 layout or flags")
	}
	count := word(12)
	if count >= uint32(bits.Len(uint(max(h.width, h.height)))) || count != 0 && h.flags&legacyMipmaps == 0 {
		return h, errors.New("invalid PowerVR v2 mipmap count or flags")
	}
	h.mips = int(count) + 1
	id := byte(h.flags)
	switch id {
	case 0x0c, 0x18:
		h.pvFormat = pvrtc.V1_2BPP
	case 0x0d, 0x19:
		h.pvFormat = pvrtc.V1_4BPP
	case 0x1c:
		h.pvFormat = pvrtc.V2_4BPP
	case 0x1d:
		h.pvFormat = pvrtc.V2_2BPP
	}
	if h.pvFormat != 0 {
		if h.pvFormat.IsV2() && h.flags&legacyTwiddle != 0 {
			return h, errors.New("unsupported twiddled PowerVR v2 PVRTC2 layout")
		}
		h.opaque = !h.pvFormat.IsV2() && h.flags&legacyAlpha == 0 && word(40) == 0
		h.format.bpp = h.pvFormat.BitsPerPixel()
		h.format.name = h.pvFormat.String()
	} else if id == 0x36 {
		if h.flags&legacyTwiddle != 0 {
			return h, errors.New("unsupported twiddled PowerVR v2 ETC layout")
		}
		h.mobile = texturemobile.ETC1
		h.format.name, h.format.bpp = h.mobile.String(), 4
	} else if block, ok := legacyBlocks[id]; ok {
		if h.flags&legacyTwiddle != 0 {
			return h, errors.New("unsupported twiddled PowerVR v2 BC layout")
		}
		h.block = block
		h.format.name, h.format.bpp = block.name, block.blockBytes*8/16
	} else {
		var ok bool
		h.format, ok = legacyFormats[id]
		if !ok {
			return h, fmt.Errorf("unsupported PowerVR v2 pixel format %#x", id)
		}
		h.luminance = h.format.name == "L8" || h.format.name == "LA88"
		masks := [4]uint32{word(28), word(32), word(36), word(40)}
		if masks != ([4]uint32{}) {
			// Some writers repeat the intensity mask in every RGB field.
			if h.luminance {
				for i := 1; i <= 2; i++ {
					if masks[i] == masks[0] {
						masks[i] = 0
					}
				}
			}
			if err := h.validateMasks(masks); err != nil {
				return h, err
			}
			h.format.masks = masks
		}
		for i, mask := range h.format.masks {
			h.shifts[i] = bits.TrailingZeros32(mask)
		}
	}
	if word(24) != uint32(h.format.bpp) && !(h.format.name == "RGB555" && word(24) == 15) {
		return h, errors.New("inconsistent PowerVR v2 bits per pixel")
	}
	if h.pvFormat != 0 && !h.pvFormat.ValidDimensions(h.width, h.height) || h.flags&legacyTwiddle != 0 && !pvrtc.ValidDimensions(h.width, h.height) {
		return h, errors.New("twiddled PowerVR dimensions must be powers of two")
	}
	w, height := h.width, h.height
	for range h.mips {
		var err error
		h.surfaceBytes, err = imagelimit.Add(h.surfaceBytes, h.levelBytes(w, height))
		if err != nil {
			return h, err
		}
		w, height = max(1, w/2), max(1, height/2)
	}
	if word(20) != uint32(h.surfaceBytes) {
		return h, errors.New("incorrect PowerVR v2 surface size")
	}
	return h, nil
}

func (h legacyHeader) validateMasks(masks [4]uint32) error {
	var used uint32
	for i, m := range masks {
		n := bits.OnesCount32(m)
		if n != bits.OnesCount32(h.format.masks[i]) || m>>h.format.bpp != 0 || used&m != 0 {
			return errors.New("inconsistent PowerVR v2 channel masks")
		}
		if m>>bits.TrailingZeros32(m) != (uint32(1)<<n)-1 {
			return errors.New("non-contiguous PowerVR v2 channel mask")
		}
		used |= m
	}
	return nil
}

func (h legacyHeader) levelBytes(w, height int) int {
	if h.mobile != 0 {
		return h.mobile.DataSize(w, height)
	}
	if h.block.blockBytes != 0 {
		return ((w + 3) / 4) * ((height + 3) / 4) * h.block.blockBytes
	}
	if h.pvFormat != 0 {
		cols, rows := h.pvFormat.WordGrid(w, height)
		return 8 * cols * rows
	}
	return w * height * (h.format.bpp / 8)
}

func legacyConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, legacyHeaderSize)
	if err != nil {
		return image.Config{}, err
	}
	h, err := readLegacy(b)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: color.NRGBAModel}, nil
}

func decodeLegacy(b []byte) (*picsetgo.Image, error) {
	if len(b) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := readLegacy(b)
	if err != nil {
		return nil, err
	}
	if h.surfaceBytes > len(b)-legacyHeaderSize {
		return nil, io.ErrUnexpectedEOF
	}
	// Early writers set the surface count to zero. A single-surface payload
	// still identifies these files unambiguously.
	if h.order.Uint32(b[48:]) == 0 && len(b)-legacyHeaderSize != h.surfaceBytes {
		return nil, errors.New("ambiguous PowerVR v2 surface count")
	}
	data := b[legacyHeaderSize : legacyHeaderSize+h.levelBytes(h.width, h.height)]
	meta := map[string]any{
		"version": 2, "width": h.width, "height": h.height, "mipmapCount": h.mips, "pixelFormat": h.format.name,
	}
	if h.mobile != 0 {
		img, err := h.mobile.Decode(data, h.width, h.height, false)
		if err != nil {
			return nil, err
		}
		rasterconvert.FlipNRGBA(img, false, h.flags&legacyFlip != 0)
		return &picsetgo.Image{Image: img, Format: "pvr", Meta: meta}, nil
	}
	if h.block.blockBytes != 0 {
		meta["sRGB"] = h.block.srgb
		p := powerHeader{
			width: h.width, height: h.height, bc: h.block.codec, baseSize: len(data),
			premultiplied: h.block.premultiplied, srgb: h.block.srgb,
		}
		img := p.decodeNRGBA(data, false, h.flags&legacyFlip != 0)
		return &picsetgo.Image{Image: img, Format: "pvr", Meta: meta}, nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, h.width, h.height))
	if h.pvFormat != 0 {
		decodePVRTC(img, data, h.pvFormat, h.opaque)
	} else {
		size := h.format.bpp / 8
		var xMask, yMask, sy int
		if h.flags&legacyTwiddle != 0 {
			xMask, yMask = mortonMasks(h.width, h.height)
		}
		for y := range h.height {
			sx := 0
			for x := range h.width {
				pos := y*h.width + x
				if h.flags&legacyTwiddle != 0 {
					pos = sx | sy
					sx = (sx - xMask) & xMask
				}
				value := h.pixelWord(data[pos*size : (pos+1)*size])
				p := [4]byte{0, 0, 0, 255}
				for i, m := range h.format.masks {
					if m != 0 {
						maxValue := m >> h.shifts[i]
						v := (value & m) >> h.shifts[i]
						p[i] = byte((v*255 + maxValue/2) / maxValue)
					}
				}
				if h.luminance {
					p[1], p[2] = p[0], p[0]
				}
				offset := (y*h.width + x) * 4
				copy(img.Pix[offset:offset+4], p[:])
			}
			sy = (sy - yMask) & yMask
		}
	}
	rasterconvert.FlipNRGBA(img, false, h.flags&legacyFlip != 0)
	return &picsetgo.Image{Image: img, Format: "pvr", Meta: meta}, nil
}

func (h legacyHeader) pixelWord(b []byte) uint32 {
	switch len(b) {
	case 1:
		return uint32(b[0])
	case 2:
		return uint32(h.order.Uint16(b))
	case 3:
		if h.order == binary.BigEndian {
			return uint32(b[0])<<16 | uint32(b[1])<<8 | uint32(b[2])
		}
		return uint32(b[2])<<16 | uint32(b[1])<<8 | uint32(b[0])
	default:
		return h.order.Uint32(b)
	}
}
