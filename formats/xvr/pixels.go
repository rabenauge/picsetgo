package xvr

import (
	"encoding/binary"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

type pixelFormat uint8

const (
	_ pixelFormat = iota
	argb8888
	xrgb8888
	abgr8888
	rgb565
	argb1555
	xrgb1555
	argb4444
	a8
	dxt1
	dxt2
	dxt3
	dxt4
	dxt5
)

var formats = [...]struct {
	name string
	unit int
}{
	argb8888: {"ARGB8888", 4}, xrgb8888: {"XRGB8888", 4}, abgr8888: {"ABGR8888", 4},
	rgb565: {"RGB565", 2}, argb1555: {"ARGB1555", 2}, xrgb1555: {"XRGB1555", 2}, argb4444: {"ARGB4444", 2}, a8: {"A8", 1},
	dxt1: {"DXT1", 8}, dxt2: {"DXT2", 16}, dxt3: {"DXT3", 16}, dxt4: {"DXT4", 16}, dxt5: {"DXT5", 16},
}

// PSO's XVRT IDs and the Xbox PVRT IDs are distinct enumerations.
var xvrtFormats = map[uint32]pixelFormat{
	1: argb8888, 2: rgb565, 3: argb1555, 4: argb4444, 6: dxt1, 7: dxt3, 8: dxt3, 9: dxt5, 10: dxt5,
	11: argb8888, 12: rgb565, 13: argb1555, 14: argb4444, 17: a8, 18: xrgb1555, 19: xrgb8888,
}
var pvrtFormats = map[byte]pixelFormat{
	2: argb1555, 3: xrgb1555, 4: argb4444, 5: rgb565, 6: argb8888, 7: xrgb8888, 19: rgb565,
	21: abgr8888, 23: abgr8888, 24: abgr8888,
}

func (f pixelFormat) blockCompressed() bool { return f >= dxt1 }

func (h header) decodePixels(data []byte) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, h.width, h.height))
	unit := formats[h.format].unit
	if h.format.blockCompressed() {
		bc := h.format
		if bc == dxt2 || bc == dxt4 {
			bc++
		}
		decode := texturebc.RGBADecoder(formats[bc].name)
		var texels [16][4]byte
		for y := 0; y < h.height; y += 4 {
			for x := 0; x < h.width; x += 4 {
				decode(data[:unit], &texels)
				data = data[unit:]
				for dy := range min(4, h.height-y) {
					width := min(4, h.width-x)
					row := dst.Pix[(y+dy)*dst.Stride+4*x:][:4*width]
					for dx := range width {
						p := texels[4*dy+dx]
						if bc != h.format {
							p = texturebc.Unpremultiply8(p, false)
						}
						copy(row[4*dx:4*dx+4], p[:])
					}
				}
			}
		}
		return dst
	}
	if h.swizzled {
		// Interleave column and row bits while each axis has bits left.
		// Subtracting a mask increments only its selected bits.
		var xMask, yMask int
		next := 1
		for bit := 1; bit < h.width || bit < h.height; bit <<= 1 {
			if bit < h.width {
				xMask |= next
				next <<= 1
			}
			if bit < h.height {
				yMask |= next
				next <<= 1
			}
		}
		sy := 0
		for y := range h.height {
			sx := 0
			for x := range h.width {
				putPixel(dst.Pix[y*dst.Stride+x*4:], h.format.unpack(data[(sx|sy)*unit:]))
				sx = (sx - xMask) & xMask
			}
			sy = (sy - yMask) & yMask
		}
		return dst
	}
	if h.format == abgr8888 {
		copy(dst.Pix, data)
		return dst
	}
	for i := 0; i < len(dst.Pix); i += 4 {
		putPixel(dst.Pix[i:], h.format.unpack(data))
		data = data[unit:]
	}
	return dst
}

func putPixel(dst []byte, c color.NRGBA) {
	pixel := dst[:4]
	pixel[0], pixel[1], pixel[2], pixel[3] = c.R, c.G, c.B, c.A
}

func (f pixelFormat) unpack(p []byte) color.NRGBA {
	switch f {
	case argb8888:
		return color.NRGBA{R: p[2], G: p[1], B: p[0], A: p[3]}
	case xrgb8888:
		return color.NRGBA{R: p[2], G: p[1], B: p[0], A: 255}
	case abgr8888:
		return color.NRGBA{R: p[0], G: p[1], B: p[2], A: p[3]}
	case rgb565:
		return gxtexture.DecodeRGB565(binary.LittleEndian.Uint16(p))
	case argb1555, xrgb1555:
		v := binary.LittleEndian.Uint16(p)
		expand := func(v uint16) byte { v &= 31; return byte(v<<3 | v>>2) }
		a := byte(255)
		if f == argb1555 && v&0x8000 == 0 {
			a = 0
		}
		return color.NRGBA{R: expand(v >> 10), G: expand(v >> 5), B: expand(v), A: a}
	case argb4444:
		return color.NRGBA{R: (p[1] & 15) * 17, G: (p[0] >> 4) * 17, B: (p[0] & 15) * 17, A: (p[1] >> 4) * 17}
	case a8:
		return color.NRGBA{A: p[0]}
	default:
		panic("unhandled XVR pixel format")
	}
}
