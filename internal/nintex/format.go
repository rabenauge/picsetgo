package nintex

import (
	"github.com/rabenauge/picsetgo/internal/bntx"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

// Format describes an uncompressed texel or a compressed block.
type Format = bntx.Format

func raw(name string, n int) Format { return Format{Name: name, Width: 1, Height: 1, Bytes: n} }
func srgb(f Format) Format {
	f.SRGB = true
	return f
}

// Use the same channel numbers as BNTX (0, 1, R, G, B, A).
var (
	rgba      = [4]byte{2, 3, 4, 5}
	luminance = [4]byte{2, 2, 2, 1}
	lumAlpha  = [4]byte{2, 2, 2, 3}
	alpha     = [4]byte{1, 1, 1, 2}
)

var gx2Formats = map[uint32]Format{
	1: raw("R8", 1), 2: raw("RG4", 1), 7: raw("RG8", 2), 8: raw("RGB565", 2),
	10: raw("RGB5A1", 2), 11: raw("RGBA4", 2), 0x19: raw("RGB10A2", 4),
	0x1a: raw("RGBA8", 4), 0x41a: srgb(raw("RGBA8", 4)),
	0x31: bntx.PixelFormat(0x1a01), 0x431: bntx.PixelFormat(0x1a06),
	0x32: bntx.PixelFormat(0x1b01), 0x432: bntx.PixelFormat(0x1b06),
	0x33: bntx.PixelFormat(0x1c01), 0x433: bntx.PixelFormat(0x1c06),
	0x34: bntx.PixelFormat(0x1d01), 0x234: bntx.PixelFormat(0x1d02),
	0x35: bntx.PixelFormat(0x1e01), 0x235: bntx.PixelFormat(0x1e02),
}

func flimFormat(id uint32) (Format, [4]byte) {
	// Map the FLIM format byte to a GX2 surface format. Zero denotes a
	// reserved ID. The last five entries were added in version 3.3.
	ids := [...]uint32{
		1, 1, 2, 7, 7, 8, 0, 10, 11, 0x1a, 0, 0,
		0x31, 0x32, 0x33, 0x34, 0x34, 0x35, 0, 0,
		0x41a, 0x431, 0x432, 0x433, 0x19,
	}
	if id >= uint32(len(ids)) {
		return Format{}, rgba
	}
	f, c := gx2Formats[ids[id]], rgba
	switch id {
	case 0, 15:
		c = luminance
	case 1, 16:
		c = alpha
	case 2, 3:
		c = lumAlpha
	}
	return f, c
}

var nvnFormats = map[uint32]Format{
	1: gx2Formats[1], 0xd: gx2Formats[7], 0x25: gx2Formats[0x1a], 0x38: gx2Formats[0x41a],
	0x39: gx2Formats[11], 0x3b: gx2Formats[10], 0x3c: gx2Formats[8], 0x3d: gx2Formats[0x19],
	0x41: gx2Formats[0x31], 0x42: gx2Formats[0x31], 0x43: gx2Formats[0x32], 0x44: gx2Formats[0x33],
	0x45: gx2Formats[0x431], 0x46: gx2Formats[0x431], 0x47: gx2Formats[0x432], 0x48: gx2Formats[0x433],
	0x49: gx2Formats[0x34], 0x4a: gx2Formats[0x234], 0x4b: gx2Formats[0x35], 0x4c: gx2Formats[0x235],
	0x4d: bntx.PixelFormat(0x2001), 0x4e: bntx.PixelFormat(0x2006),
	0x4f: bntx.PixelFormat(0x1f05), 0x50: bntx.PixelFormat(0x1f0a),
}

func nvnFormat(id uint32) Format {
	if id >= 0x79 && id <= 0x94 {
		astc := texturemobile.ASTC4x4 + texturemobile.Format((id-0x79)%14)
		w, h, n := astc.BlockSize()
		return Format{Name: astc.String(), ASTC: astc, Width: w, Height: h, Bytes: n, SRGB: id >= 0x87}
	}
	return nvnFormats[id]
}

func (t Texture) ChannelOrder() string {
	var b [4]byte
	for i, c := range t.Channels {
		b[i] = "01rgba"[c]
	}
	return string(b[:])
}
