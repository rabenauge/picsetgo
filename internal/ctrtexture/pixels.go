package ctrtexture

import (
	"encoding/binary"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

// Pixels reads one row of tiles at a time and crops padding at the edges.
func (s Surface) Pixels(r io.ReaderAt) (*image.NRGBA, error) {
	if err := imagelimit.Dimensions(s.Width, s.Height); err != nil {
		return nil, err
	}
	if _, err := imagelimit.Bytes(s.Width, s.Height, 4); err != nil {
		return nil, err
	}
	tileBytes := 8 * s.Format.Bits()
	row := make([]byte, ((s.Width+7)/8)*tileBytes)
	out := image.NewNRGBA(image.Rect(0, 0, s.Width, s.Height))
	for y := 0; y < s.Height; y += 8 {
		if _, err := r.ReadAt(row, s.Offset+int64(y)*int64(s.Stride)*int64(s.Format.Bits())/8); err != nil {
			return nil, err
		}
		for x := 0; x < s.Width; x += 8 {
			tile := row[x/8*tileBytes:][:tileBytes]
			if s.Format == ETC1 || s.Format == ETC1A4 {
				etcTile(out, x, y, tile, s.Format == ETC1A4)
				continue
			}
			// Interleave the three low bits of x and y (Morton order).
			spread := [8]int{0, 1, 4, 5, 16, 17, 20, 21}
			for dy := 0; dy < min(8, s.Height-y); dy++ {
				for dx := 0; dx < min(8, s.Width-x); dx++ {
					out.SetNRGBA(x+dx, y+dy, s.Format.sample(tile, spread[dx]|spread[dy]<<1))
				}
			}
		}
	}
	return out, nil
}

func five(v uint16) byte { v &= 31; return byte(v<<3 | v>>2) }
func six(v uint16) byte  { v &= 63; return byte(v<<2 | v>>4) }

func (f Format) sample(b []byte, i int) color.NRGBA {
	switch f {
	case RGBA8:
		p := b[i*4:]
		return color.NRGBA{p[3], p[2], p[1], p[0]}
	case RGB8:
		p := b[i*3:]
		return color.NRGBA{p[2], p[1], p[0], 255}
	case RGBA5551:
		v := le.Uint16(b[2*i:])
		return color.NRGBA{five(v >> 11), five(v >> 6), five(v >> 1), byte(v&1) * 255}
	case RGB565:
		v := le.Uint16(b[2*i:])
		return color.NRGBA{five(v >> 11), six(v >> 5), five(v), 255}
	case RGBA4444:
		v := le.Uint16(b[2*i:])
		return color.NRGBA{byte(v>>12) * 17, byte(v>>8&15) * 17, byte(v>>4&15) * 17, byte(v&15) * 17}
	case HILO8:
		return color.NRGBA{b[2*i+1], b[2*i], 0, 255}
	case LA8:
		l := b[2*i+1]
		return color.NRGBA{l, l, l, b[2*i]}
	case LA4:
		l := (b[i] >> 4) * 17
		return color.NRGBA{l, l, l, (b[i] & 15) * 17}
	case L8:
		return color.NRGBA{b[i], b[i], b[i], 255}
	case A8:
		return color.NRGBA{255, 255, 255, b[i]}
	case A4, L4:
		v := (b[i/2] >> uint(4*(i&1)) & 15) * 17
		if f == A4 {
			return color.NRGBA{255, 255, 255, v}
		}
		return color.NRGBA{v, v, v, 255}
	}
	panic("unhandled 3DS sample format")
}

func etcTile(out *image.NRGBA, x, y int, b []byte, alpha bool) {
	var block [16][4]byte
	var encoded [8]byte
	for j := range 4 {
		// 3DS stores each 64-bit ETC1 word little-endian. ETC1A4
		// prefixes it with sixteen column-major alpha nibbles.
		a := ^uint64(0)
		if alpha {
			a = le.Uint64(b)
			b = b[8:]
		}
		binary.BigEndian.PutUint64(encoded[:], le.Uint64(b))
		b = b[8:]
		texturemobile.ETC1.DecodeETCBlock(encoded[:], &block)
		bx, by := x+4*(j%2), y+4*(j/2)
		for dy := 0; dy < min(4, out.Rect.Dy()-by); dy++ {
			for dx := 0; dx < min(4, out.Rect.Dx()-bx); dx++ {
				p := block[dy*4+dx]
				out.SetNRGBA(bx+dx, by+dy, color.NRGBA{p[0], p[1], p[2], byte(a>>(4*(4*dx+dy))&15) * 17})
			}
		}
	}
}
