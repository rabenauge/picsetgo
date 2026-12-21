package pvr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/pvrtc"
)

// DreamcastLayouts lists the layout bytes that identify a Dreamcast PVRT chunk.
// Xbox and PlayStation 2 textures also use the PVRT signature.
const DreamcastLayouts = "\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0b\x0d\x10\x11\x12"

const (
	dcSquare        = 0x01
	dcSquareMips    = 0x02
	dcVQ            = 0x03
	dcVQMips        = 0x04
	dcIndex4        = 0x05
	dcIndex4Mips    = 0x06
	dcIndex8        = 0x07
	dcIndex8Mips    = 0x08
	dcRectangle     = 0x09
	dcStride        = 0x0b
	dcRectTwiddled  = 0x0d
	dcSmallVQ       = 0x10
	dcSmallVQMips   = 0x11
	dcSquareMipsAlt = 0x12
)

func dreamcastMatch(b []byte) bool {
	if len(b) >= 8 && string(b[:4]) == "GBIX" {
		size := binary.LittleEndian.Uint32(b[4:])
		if (size != 4 && size != 8) || len(b) < 8+int(size) {
			return false
		}
		b = b[8+size:]
	}
	return len(b) >= 10 && string(b[:4]) == "PVRT" && strings.IndexByte(DreamcastLayouts, b[9]) >= 0
}

type dcHeader struct {
	width, height                        int
	pixel, layout                        byte
	hasIndex, mips, twiddled             bool
	globalIndex                          uint32
	bpp, bookBytes, baseOffset, bodySize int
}

func readDCHeader(r io.Reader) (dcHeader, error) {
	var h dcHeader
	chunk, err := imagereader.Header(r, 8)
	if err != nil {
		return h, err
	}
	if string(chunk[:4]) == "GBIX" {
		size := binary.LittleEndian.Uint32(chunk[4:])
		if size != 4 && size != 8 {
			return h, errors.New("invalid Dreamcast GBIX length")
		}
		index, err := imagereader.Header(r, int(size))
		if err != nil {
			return h, err
		}
		h.globalIndex, h.hasIndex = binary.LittleEndian.Uint32(index), true
		chunk, err = imagereader.Header(r, 8)
		if err != nil {
			return h, err
		}
	}
	if string(chunk[:4]) != "PVRT" {
		return h, errors.New("missing Dreamcast PVRT signature")
	}
	size := binary.LittleEndian.Uint32(chunk[4:])
	if size < 8 || size > imagelimit.MaxBytes-8 {
		return h, errors.New("invalid Dreamcast PVRT length")
	}
	h.bodySize = int(size) - 8
	fields, err := imagereader.Header(r, 8)
	if err != nil {
		return h, err
	}
	h.pixel, h.layout = fields[0], fields[1]
	h.width, h.height = int(binary.LittleEndian.Uint16(fields[4:])), int(binary.LittleEndian.Uint16(fields[6:]))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	h.bpp = 16
	h.twiddled = true
	// Mip levels precede the base level, smallest first. The padding
	// before the 1x1 level differs between Sega's two direct-color layouts.
	switch h.layout {
	case dcSquare, dcRectTwiddled:
	case dcSquareMips:
		h.mips, h.baseOffset = true, 2
	case dcSquareMipsAlt:
		h.mips, h.baseOffset = true, 6
	case dcRectangle, dcStride:
		h.twiddled = false
	case dcIndex4, dcIndex4Mips:
		h.bpp = 4
		if h.layout == dcIndex4Mips {
			h.mips, h.baseOffset = true, 1
		}
	case dcIndex8, dcIndex8Mips:
		h.bpp = 8
		if h.layout == dcIndex8Mips {
			h.mips, h.baseOffset = true, 3
		}
	case dcVQ, dcVQMips, dcSmallVQ, dcSmallVQMips:
		h.bpp = 2
		h.mips = h.layout == dcVQMips || h.layout == dcSmallVQMips
		h.bookBytes = 2048
		if h.layout == dcSmallVQ || h.layout == dcSmallVQMips {
			h.bookBytes = dcSmallBookBytes(h.width, h.mips)
		}
		h.baseOffset = h.bookBytes
		if h.width < 2 || h.height < 2 {
			return h, errors.New("Dreamcast VQ requires 2x2 blocks")
		}
	default:
		return h, fmt.Errorf("unsupported Dreamcast PVRT layout %#x", h.layout)
	}
	if h.twiddled && (h.width&(h.width-1) != 0 || h.height&(h.height-1) != 0) {
		return h, errors.New("twiddled Dreamcast dimensions must be powers of two")
	}
	if (h.mips || h.layout == dcSquare) && h.width != h.height {
		return h, errors.New("square Dreamcast layout has unequal dimensions")
	}
	if !h.indexed() {
		if h.pixel > 3 {
			return h, fmt.Errorf("unsupported Dreamcast pixel format %#x", h.pixel)
		}
		if h.pixel == 3 && h.width%2 != 0 {
			return h, errors.New("Dreamcast YUV422 requires an even width")
		}
	}
	if h.mips {
		for side := 1; side < h.width; side *= 2 {
			h.baseOffset += max(1, side*side*h.bpp/8)
		}
	}
	baseBytes := (h.width*h.height*h.bpp + 7) / 8
	if h.baseOffset+baseBytes > h.bodySize {
		return h, fmt.Errorf("Dreamcast PVRT chunk too small for base image: %w", io.ErrUnexpectedEOF)
	}
	return h, nil
}

func (h dcHeader) indexed() bool { return h.bpp == 4 || h.bpp == 8 }

func dcSmallBookBytes(width int, mips bool) int {
	switch {
	case width <= 16:
		return 128
	case width <= 32 && mips:
		return 512
	case width <= 32:
		return 256
	case width <= 64 && !mips:
		return 1024
	default:
		return 2048
	}
}

func dreamcastConfig(r io.Reader) (image.Config, error) {
	h, err := readDCHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: color.NRGBAModel}, nil
}

var dcPixelNames = [...]string{"ARGB1555", "RGB565", "ARGB4444", "YUV422", "BUMP", "INDEX4", "ARGB8888"}

func decodeDreamcast(data, palette []byte) (*picsetgo.Image, error) {
	r := bytes.NewReader(data)
	h, err := readDCHeader(r)
	if err != nil {
		return nil, err
	}
	if r.Len() < h.bodySize {
		return nil, io.ErrUnexpectedEOF
	}
	start := len(data) - r.Len()
	body := data[start : start+h.bodySize]
	meta := map[string]any{"width": h.width, "height": h.height, "dataFormat": h.layout, "mipLevel": 0, "hasMipmaps": h.mips, "twiddled": h.twiddled}
	if h.hasIndex {
		meta["globalIndex"] = h.globalIndex
	}
	var colors []color.NRGBA
	if h.indexed() {
		if palette == nil {
			return nil, &picsetgo.CompanionRequiredError{
				Extension: Decoder{}.PaletteExtension(),
				Kind:      "palette",
				Err:       errors.New("Dreamcast PVR requires an external PVP (PVPL) palette"),
			}
		}
		var format byte
		colors, format, err = dcPalette(palette, 1<<h.bpp)
		if err != nil {
			return nil, err
		}
		meta["pixelFormat"] = fmt.Sprintf("INDEX%d", h.bpp)
		meta["paletteFormat"] = dcPixelNames[format]
		meta["paletteEntries"] = len(colors)
		meta["paletteSource"] = "external"
	} else {
		if palette != nil {
			return nil, errors.New("Dreamcast texture does not use a companion palette")
		}
		meta["pixelFormat"] = dcPixelNames[h.pixel]
		if h.bookBytes != 0 {
			colors = make([]color.NRGBA, h.bookBytes/2)
			for i := range colors {
				colors[i] = dcColor(body, h.pixel, i, 2)
			}
		}
	}
	img, err := h.decodePixels(body[h.baseOffset:], colors)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: "pvr", Meta: meta}, nil
}

func dcPalette(b []byte, limit int) ([]color.NRGBA, byte, error) {
	if len(b) < 16 {
		return nil, 0, io.ErrUnexpectedEOF
	}
	if string(b[:4]) != "PVPL" {
		return nil, 0, errors.New("missing Dreamcast PVPL palette signature")
	}
	format := b[8]
	unit := 2
	switch format {
	case 0, 1, 2:
	case 6:
		unit = 4
	default:
		return nil, 0, fmt.Errorf("unsupported Dreamcast palette format %#x", format)
	}
	size := binary.LittleEndian.Uint32(b[4:])
	count := int(binary.LittleEndian.Uint16(b[14:]))
	if count == 0 || size < uint32(8+unit*count) || uint64(size) > uint64(len(b)-8) {
		return nil, 0, errors.New("invalid Dreamcast PVPL length or entry count")
	}
	colors := make([]color.NRGBA, min(count, limit))
	for i := range colors {
		colors[i] = dcColor(b[16:], format, i, 1)
	}
	return colors, format, nil
}

// dcColor reads one little-endian texel. YUV rows share chroma horizontally.
// The neighboring word is one position away in scan order and two in a
// twiddled 2x2 block, including VQ codebook entries.
func dcColor(b []byte, format byte, i, pairBit int) color.NRGBA {
	if format == 6 {
		p := b[4*i:]
		return color.NRGBA{R: p[2], G: p[1], B: p[0], A: p[3]}
	}
	p := b[2*i:]
	switch format {
	case 0:
		v := binary.LittleEndian.Uint16(p)
		expand := func(v uint16) byte { v &= 31; return byte(v<<3 | v>>2) }
		return color.NRGBA{R: expand(v >> 10), G: expand(v >> 5), B: expand(v), A: byte(v>>15) * 255}
	case 1:
		return gxtexture.DecodeRGB565(binary.LittleEndian.Uint16(p))
	case 2:
		return color.NRGBA{R: (p[1] & 15) * 17, G: (p[0] >> 4) * 17, B: (p[0] & 15) * 17, A: (p[1] >> 4) * 17}
	default: // YUV422. Fixed-point coefficients used by the Dreamcast PVR.
		u := int(b[2*(i&^pairBit)]) - 128
		v := int(b[2*(i|pairBit)]) - 128
		y := int(p[1])
		clamp := func(n int) byte { return byte(max(0, min(255, n))) }
		return color.NRGBA{R: clamp(y + 11*v/8), G: clamp(y - (11*u+22*v)/32), B: clamp(y + 110*u/64), A: 255}
	}
}

// Subtracting an axis mask increments that coordinate in Morton order.
// On rectangular textures the longer axis occupies the remaining high bits.
func mortonMasks(width, height int) (xMask, yMask int) {
	return pvrtc.MortonIndex(width-1, 0, width, height), pvrtc.MortonIndex(0, height-1, width, height)
}

func (h dcHeader) decodePixels(data []byte, colors []color.NRGBA) (*image.NRGBA, error) {
	var xMask, yMask, sy int
	pairBit := 1
	if h.twiddled {
		xMask, yMask = mortonMasks(h.width, h.height)
		if min(h.width, h.height) > 1 {
			pairBit = 2
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, h.width, h.height))
	for y := range h.height {
		sx := 0
		for x := range h.width {
			i := y*h.width + x
			if h.twiddled {
				i = sx | sy
				sx = (sx - xMask) & xMask
			}
			var c color.NRGBA
			switch h.bpp {
			case 16:
				c = dcColor(data, h.pixel, i, pairBit)
			default:
				var entry int
				switch h.bpp {
				case 2:
					entry = int(data[i/4])*4 + (i & 3)
				case 4:
					entry = int(data[i/2] >> ((i & 1) * 4) & 15)
				case 8:
					entry = int(data[i])
				}
				if entry >= len(colors) {
					return nil, fmt.Errorf("Dreamcast texture color index %d out of bounds", entry)
				}
				c = colors[entry]
			}
			offset := y*img.Stride + 4*x
			pixel := img.Pix[offset : offset+4]
			pixel[0], pixel[1], pixel[2], pixel[3] = c.R, c.G, c.B, c.A
		}
		sy = (sy - yMask) & yMask
	}
	return img, nil
}
