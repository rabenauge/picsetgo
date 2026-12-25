package gnf

import (
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/ddsbptc"
	native "github.com/rabenauge/picsetgo/internal/gnf"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

// FloatImage retains native BC6H half-float RGB samples.
type FloatImage = texturebc.FloatImage

func pixels(r io.ReaderAt, s surface, t native.Texture, f native.Format) (image.Image, error) {
	rect := image.Rect(0, 0, s.width, s.height)
	var out *image.NRGBA
	var hdr *FloatImage
	var decode func([]byte, *[16][4]byte)
	if f.HDR {
		hdr = &FloatImage{Rect: rect, Pix: make([]uint16, s.width*s.height*3)}
	} else {
		out = image.NewNRGBA(rect)
		if f.BC != "" {
			decode = texturebc.RGBADecoder(f.BC)
		}
	}
	// Read only one band of tiles at a time, even on a large mip chain.
	rows := 1
	if t.TileMode == native.Thin1D {
		rows = 8
	}
	band := make([]byte, s.pitch*rows*f.Bytes)
	var rgba [16][4]byte
	var rgb [16][4]uint16
	c := t.Channels
	for y := 0; y < s.height; y += f.Block {
		by := y / f.Block
		if by%rows == 0 {
			if _, err := r.ReadAt(band, s.start+int64(by*s.pitch*f.Bytes)); err != nil {
				return nil, err
			}
		}
		for x := 0; x < s.width; x += f.Block {
			bx := x / f.Block
			index := bx
			if rows == 8 {
				index = bx/8*64 + morton(bx, by)
			}
			block := band[index*f.Bytes : (index+1)*f.Bytes]
			switch {
			case f.HDR:
				ddsbptc.DecodeBC6H(block, f.Signed, &rgb)
			case decode != nil:
				decode(block, &rgba)
			default:
				copy(rgba[0][:], block)
			}
			for j := range min(f.Block, s.height-y) {
				for i := range min(f.Block, s.width-x) {
					k := (y+j)*s.width + x + i
					if f.HDR {
						p := rgb[j*4+i]
						ch := [6]uint16{0, 0x3c00, p[0], p[1], p[2], 0x3c00}
						hdr.Pix[k*3], hdr.Pix[k*3+1], hdr.Pix[k*3+2] = ch[c[0]], ch[c[1]], ch[c[2]]
					} else {
						p := rgba[j*4+i]
						if t.ID == 38 {
							p[1], p[2] = 0, 0
						}
						ch := [6]byte{0, 255, p[0], p[1], p[2], p[3]}
						dst := out.Pix[k*4:][:4]
						dst[0], dst[1], dst[2], dst[3] = ch[c[0]], ch[c[1]], ch[c[2]], ch[c[3]]
					}
				}
			}
		}
	}
	if hdr != nil {
		return hdr, nil
	}
	return out, nil
}
