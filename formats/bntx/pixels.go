package bntx

import (
	"fmt"
	"image"
	"io"

	native "github.com/rabenauge/picsetgo/internal/bntx"
	"github.com/rabenauge/picsetgo/internal/ddsbptc"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/texturemobile/astcblock"
)

// FloatImage retains native BC6H half-float RGB samples.
type FloatImage = texturebc.FloatImage

type layout struct {
	pitch, gobs, blockHeight int64
}

func surfaceLayout(t native.Texture, f native.Format, w, h, level int, span int64) (layout, int, error) {
	row := int64((w+f.Width-1)/f.Width) * int64(f.Bytes)
	rows := int64((h + f.Height - 1) / f.Height)
	var s layout
	if t.TileMode == 1 {
		s.pitch = (row + 31) &^ 31
		if span == row*rows {
			s.pitch = row
		}
	} else {
		s = blockLayout(row, rows, level, t.Layout&7)
	}
	// The address increases along either axis. Each unit divides a 16-byte
	// sector, so the bottom-right unit ends at the last byte we need.
	n := s.offset(row-int64(f.Bytes), rows-1) + int64(f.Bytes)
	if n > span || n > imagelimit.MaxBytes {
		return s, 0, io.ErrUnexpectedEOF
	}
	return s, int(n), nil
}

func blockLayout(row, rows int64, level int, heightLog2 uint32) layout {
	s := layout{gobs: (row + 63) / 64, blockHeight: 1 << heightLog2}
	// Small mips use progressively shorter stacks of 64-byte x 8-row GOBs.
	for level > 0 && s.blockHeight > 1 && rows <= s.blockHeight*4 {
		s.blockHeight /= 2
	}
	return s
}

// offset maps byte column x and block row y to a Tegra X1 surface address.
func (s layout) offset(x, y int64) int64 {
	if s.pitch != 0 {
		return y*s.pitch + x
	}
	stack := y/(8*s.blockHeight)*s.gobs + x/64
	gob := stack*s.blockHeight + (y/8)%s.blockHeight
	return gob*512 + gobOffset(x, y)
}

func gobOffset(x, y int64) int64 {
	return x%64/32*256 + y%8/2*64 + x%32/16*32 + y%2*16 + x%16
}

func pixels(data []byte, s layout, t native.Texture, f native.Format, w, h int) (image.Image, error) {
	rect := image.Rect(0, 0, w, h)
	var out *image.NRGBA
	var hdr *FloatImage
	var decode func([]byte, *[16][4]byte)
	if f.HDR {
		hdr = &FloatImage{Rect: rect, Pix: make([]uint16, w*h*3)}
	} else {
		out = image.NewNRGBA(rect)
		if f.BC != "" {
			decode = texturebc.RGBADecoder(f.BC)
		}
	}
	var rgba [16][4]byte
	var rgb [16][4]uint16
	c := t.Channels
	for y, row := 0, int64(0); y < h; y, row = y+f.Height, row+1 {
		for x, col := 0, int64(0); x < w; x, col = x+f.Width, col+int64(f.Bytes) {
			off := int(s.offset(col, row))
			block := data[off : off+f.Bytes]
			dx, dy := min(f.Width, w-x), min(f.Height, h-y)
			switch {
			case f.ASTC != 0:
				if err := astcblock.Decode(block, f.Width, f.Height, f.SRGB, out.Pix[out.PixOffset(x, y):], out.Stride, dx, dy); err != nil {
					return nil, fmt.Errorf("BNTX ASTC block (%d,%d): %w", x/f.Width, y/f.Height, err)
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
						if t.ID>>8 == 0x1d {
							p[1], p[2] = 0, 0
						}
						copy(out.Pix[out.PixOffset(x+i, y+j):], p[:])
					}
				}
			default:
				p := out.Pix[out.PixOffset(x, y):]
				p[3] = 255
				copy(p, block)
				if t.ID>>8 == 0x0c {
					p[0], p[2] = p[2], p[0]
				}
			}
		}
	}
	if hdr != nil {
		return hdr, nil
	}
	if t.Swizzle != "rgba" {
		for p := out.Pix; len(p) > 0; p = p[4:] {
			ch := [6]byte{0, 255, p[0], p[1], p[2], p[3]}
			p[0], p[1], p[2], p[3] = ch[c[0]], ch[c[1]], ch[c[2]], ch[c[3]]
		}
	}
	return out, nil
}
