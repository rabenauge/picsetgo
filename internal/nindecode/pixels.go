package nindecode

import (
	"encoding/binary"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/ddsbptc"
	"github.com/rabenauge/picsetgo/internal/nintex"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/texturemobile/astcblock"
)

// Pixels decodes a validated GPU surface. Offset takes a byte column and
// block row. Channel selectors follow the BNTX order 0, 1, R, G, B, A.
func Pixels(data []byte, offset func(int64, int64) int64, c [4]byte, f nintex.Format, w, h int) (image.Image, error) {
	rect := image.Rect(0, 0, w, h)
	if f.Name == "RGB10A2" {
		return rgb10(data, offset, c, rect), nil
	}
	var out *image.NRGBA
	var hdr *texturebc.FloatImage
	var decode func([]byte, *[16][4]byte)
	if f.HDR {
		hdr = &texturebc.FloatImage{Rect: rect, Pix: make([]uint16, w*h*3)}
	} else {
		out = image.NewNRGBA(rect)
		if f.BC != "" {
			decode = texturebc.RGBADecoder(f.BC)
		}
	}
	var rgba [16][4]byte
	var rgb [16][4]uint16

	for y, row := 0, int64(0); y < h; y, row = y+f.Height, row+1 {
		for x, col := 0, int64(0); x < w; x, col = x+f.Width, col+int64(f.Bytes) {
			off := int(offset(col, row))
			block := data[off : off+f.Bytes]
			dx, dy := min(f.Width, w-x), min(f.Height, h-y)
			switch {
			case f.ASTC != 0:
				if err := astcblock.Decode(block, f.Width, f.Height, f.SRGB, out.Pix[out.PixOffset(x, y):], out.Stride, dx, dy); err != nil {
					return nil, fmt.Errorf("ASTC block (%d,%d): %w", x/f.Width, y/f.Height, err)
				}
			case f.HDR:
				ddsbptc.DecodeBC6H(block, f.Signed, &rgb)
				for j := range dy {
					for i := range dx {
						p := rgb[j*4+i]
						ch := [6]uint16{0, 0x3c00, p[0], p[1], p[2], 0x3c00}
						k := ((y+j)*w + x + i) * 3
						hdr.Pix[k], hdr.Pix[k+1], hdr.Pix[k+2] = ch[c[0]], ch[c[1]], ch[c[2]]
					}
				}
			case decode != nil:
				decode(block, &rgba)
				for j := range dy {
					for i := range dx {
						p := rgba[j*4+i]
						if f.BC == "BC4_UNORM" || f.BC == "BC4_SNORM" {
							p[1], p[2] = 0, 0
						}
						copy(out.Pix[out.PixOffset(x+i, y+j):], p[:])
					}
				}
			default:
				p := out.Pix[out.PixOffset(x, y):]
				p[3] = 255
				unpack(p, block, f.Name)
				if f.Name == "BGRA8_UNORM" {
					p[0], p[2] = p[2], p[0]
				}
			}
		}
	}
	if hdr != nil {
		return hdr, nil
	}
	if c != [4]byte{2, 3, 4, 5} {
		for p := out.Pix; len(p) > 0; p = p[4:] {
			ch := [6]byte{0, 255, p[0], p[1], p[2], p[3]}
			p[0], p[1], p[2], p[3] = ch[c[0]], ch[c[1]], ch[c[2]], ch[c[3]]
		}
	}
	return out, nil
}

func unpack(p, b []byte, name string) {
	expand5 := func(v byte) byte { v &= 31; return v<<3 | v>>2 }
	switch name {
	case "RG4":
		p[0], p[1] = (b[0]&15)*17, (b[0]>>4)*17
	case "RGBA4":
		p[0], p[1], p[2], p[3] = (b[0]&15)*17, (b[0]>>4)*17, (b[1]&15)*17, (b[1]>>4)*17
	case "RGB5A1", "RGB565":
		v := binary.LittleEndian.Uint16(b)
		p[0] = expand5(b[0])
		if name == "RGB5A1" {
			p[1], p[2], p[3] = expand5(byte(v>>5)), expand5(byte(v>>10)), byte(v>>15)*255
		} else {
			g := byte(v>>5) & 63
			p[1], p[2] = g<<2|g>>4, expand5(byte(v>>11))
		}
	default:
		copy(p, b)
	}
}

func rgb10(data []byte, offset func(int64, int64) int64, c [4]byte, rect image.Rectangle) *image.NRGBA64 {
	out := image.NewNRGBA64(rect)
	expand := func(v uint32) uint16 { return uint16((v & 1023) * 65535 / 1023) }
	for y := range rect.Dy() {
		for x := range rect.Dx() {
			v := binary.LittleEndian.Uint32(data[offset(int64(x)*4, int64(y)):])
			ch := [6]uint16{0, 65535, expand(v), expand(v >> 10), expand(v >> 20), uint16(v>>30) * 21845}
			p := out.Pix[out.PixOffset(x, y):]
			for i, k := range c {
				binary.BigEndian.PutUint16(p[2*i:], ch[k])
			}
		}
	}
	return out
}
