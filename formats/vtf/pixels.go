package vtf

import (
	"encoding/binary"
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/ddsbptc"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

// FloatImage retains native BC6H RGB samples as IEEE 754 binary16 bits.
// At provides a tone-mapped SDR preview.
type FloatImage = texturebc.FloatImage

// IDs are Valve's PC ImageFormat enumeration.
type formatID uint32

const (
	rgba8888 formatID = iota
	abgr8888
	rgb888
	bgr888
	rgb565
	i8
	ia88
	_ // P8 requires a palette.
	a8
	rgbBluescreen
	bgrBluescreen
	argb8888
	bgra8888
	dxt1
	dxt3
	dxt5
	bgrx8888
	bgr565
	bgrx5551
	bgra4444
	dxt1Alpha
	bgra5551
)

// Alien Swarm and Source SDK 2013 assign different IDs to the same blocks.
const (
	ati2nASW           formatID = 34
	ati1nASW           formatID = 35
	ati2nSDK2013       formatID = 37
	ati1nSDK2013       formatID = 38
	titanfallBC6H      formatID = 66
	titanfallBC7       formatID = 67
	strataR8           formatID = 69
	strataBC7          formatID = 70
	strataBC6HSigned   formatID = 71
	strataBC6HUnsigned formatID = 72
	strataBC5          formatID = 73
	strataBC4          formatID = 74
)

var formats = [...]struct {
	name string
	unit int // bytes per pixel or 4x4 block
	bc   string
}{
	rgba8888: {"RGBA8888", 4, ""}, abgr8888: {"ABGR8888", 4, ""},
	rgb888: {"RGB888", 3, ""}, bgr888: {"BGR888", 3, ""},
	rgb565: {"RGB565", 2, ""}, i8: {"I8", 1, ""}, ia88: {"IA88", 2, ""}, a8: {"A8", 1, ""},
	rgbBluescreen: {"RGB888_BLUESCREEN", 3, ""}, bgrBluescreen: {"BGR888_BLUESCREEN", 3, ""},
	argb8888: {"ARGB8888", 4, ""}, bgra8888: {"BGRA8888", 4, ""},
	dxt1: {"DXT1", 8, "DXT1"}, dxt3: {"DXT3", 16, "DXT3"}, dxt5: {"DXT5", 16, "DXT5"},
	bgrx8888: {"BGRX8888", 4, ""}, bgr565: {"BGR565", 2, ""},
	bgrx5551: {"BGRX5551", 2, ""}, bgra4444: {"BGRA4444", 2, ""},
	dxt1Alpha: {"DXT1_ONEBITALPHA", 8, "DXT1"}, bgra5551: {"BGRA5551", 2, ""},
	ati2nASW: {"ATI2N", 16, "BC5_UNORM"}, ati1nASW: {"ATI1N", 8, "BC4_UNORM"},
	ati2nSDK2013: {"ATI2N", 16, "BC5_UNORM"}, ati1nSDK2013: {"ATI1N", 8, "BC4_UNORM"},
	titanfallBC6H: {"BC6H_UF16", 16, "BC6H_UF16"}, titanfallBC7: {"BC7", 16, "BC7"},
	strataR8: {"R8", 1, ""}, strataBC7: {"BC7", 16, "BC7"},
	strataBC6HSigned: {"BC6H_SF16", 16, "BC6H_SF16"}, strataBC6HUnsigned: {"BC6H_UF16", 16, "BC6H_UF16"},
	strataBC5: {"BC5", 16, "BC5_UNORM"}, strataBC4: {"BC4", 8, "BC4_UNORM"},
}

func (f formatID) hdr() bool {
	return f == titanfallBC6H || f == strataBC6HUnsigned || f == strataBC6HSigned
}

func (f formatID) supported() bool { return f < formatID(len(formats)) && formats[f].unit != 0 }

func (f formatID) surfaceSize(w, height int) int64 {
	if formats[f].bc != "" {
		w, height = (w+3)/4, (height+3)/4
	}
	return int64(w) * int64(height) * int64(formats[f].unit)
}

func (h header) readPixels(r io.Reader) (image.Image, error) {
	rect := image.Rect(0, 0, h.width, h.height)
	f := formats[h.format]
	if h.format.hdr() {
		pix, err := readBlocks(r, h, 3, func(block []byte, texels *[16][4]uint16) {
			ddsbptc.DecodeBC6H(block, h.format == strataBC6HSigned, texels)
		})
		if err != nil {
			return nil, err
		}
		return &FloatImage{Rect: rect, Pix: pix}, nil
	}
	if f.bc != "" {
		decode := texturebc.RGBADecoder(f.bc)
		if h.format == dxt1 {
			decodeDXT1 := decode
			decode = func(block []byte, texels *[16][4]byte) {
				decodeDXT1(block, texels)
				for i := range texels {
					texels[i][3] = 255
				}
			}
		}
		pix, err := readBlocks(r, h, 4, decode)
		if err != nil {
			return nil, err
		}
		return &image.NRGBA{Pix: pix, Stride: h.width * 4, Rect: rect}, nil
	}
	var img *image.NRGBA
	row := make([]byte, h.width*f.unit)
	for y := range h.height {
		if _, err := io.ReadFull(r, row); err != nil {
			return nil, err
		}
		if img == nil {
			img = image.NewNRGBA(rect)
		}
		dst := img.Pix[y*img.Stride:][:img.Stride]
		h.format.unpackRow(dst, row)
	}
	return img, nil
}

func readBlocks[T byte | uint16](r io.Reader, h header, channels int, decode func([]byte, *[16][4]T)) ([]T, error) {
	var pix []T
	var texels [16][4]T
	unit := formats[h.format].unit
	row := make([]byte, (h.width+3)/4*unit)
	for y := 0; y < h.height; y += 4 {
		if _, err := io.ReadFull(r, row); err != nil {
			return nil, err
		}
		if pix == nil {
			pix = make([]T, h.width*h.height*channels)
		}
		for x := 0; x < h.width; x += 4 {
			decode(row[x/4*unit:][:unit], &texels)
			for dy := range min(4, h.height-y) {
				dst := pix[((y+dy)*h.width+x)*channels:]
				for dx := range min(4, h.width-x) {
					copy(dst[channels*dx:], texels[4*dy+dx][:channels])
				}
			}
		}
	}
	return pix, nil
}

func (f formatID) unpackRow(dst, src []byte) {
	switch f {
	case rgba8888, bgra8888:
		rasterconvert.ExpandRGB8(dst, src, 4, f == bgra8888)
	case abgr8888:
		for i := 0; i < len(src); i += 4 {
			binary.LittleEndian.PutUint32(dst[i:], binary.BigEndian.Uint32(src[i:]))
		}
	case argb8888:
		for i := 0; i < len(src); i += 4 {
			p, q := src[i:][:4], dst[i:][:4]
			q[0], q[1], q[2], q[3] = p[1], p[2], p[3], p[0]
		}
	case bgrx8888:
		rasterconvert.OpaqueRGBRow(dst, src, 4, 2, 1, 0)
	case rgb888, bgr888, rgbBluescreen, bgrBluescreen:
		rasterconvert.ExpandRGB8(dst, src, 3, f == bgr888 || f == bgrBluescreen)
		if f == rgbBluescreen || f == bgrBluescreen {
			for i := 0; i < len(dst); i += 4 {
				q := dst[i:][:4]
				if q[0] == 0 && q[1] == 0 && q[2] == 255 {
					clear(q)
				}
			}
		}
	case strataR8:
		rasterconvert.ExpandRGB8(dst, src, 1, false)
	case i8:
		rasterconvert.OpaqueRGBRow(dst, src, 1, 0, 0, 0)
	case ia88:
		for x := range len(dst) / 4 {
			v := src[2*x]
			*(*[4]byte)(dst[4*x:]) = [4]byte{v, v, v, src[2*x+1]}
		}
	case a8:
		for x, a := range src {
			*(*[4]byte)(dst[4*x:]) = [4]byte{0, 0, 0, a}
		}
	case rgb565, bgr565:
		for x := range len(dst) / 4 {
			v := binary.LittleEndian.Uint16(src[2*x:])
			r, g, b := expand5(v), expand6(v>>5), expand5(v>>11)
			if f == bgr565 {
				r, b = b, r
			}
			*(*[4]byte)(dst[4*x:]) = [4]byte{r, g, b, 255}
		}
	case bgrx5551, bgra5551:
		for x := range len(dst) / 4 {
			v := binary.LittleEndian.Uint16(src[2*x:])
			a := byte(255)
			if f == bgra5551 && v&0x8000 == 0 {
				a = 0
			}
			*(*[4]byte)(dst[4*x:]) = [4]byte{expand5(v >> 10), expand5(v >> 5), expand5(v), a}
		}
	case bgra4444:
		for x := range len(dst) / 4 {
			p := src[2*x:][:2]
			*(*[4]byte)(dst[4*x:]) = [4]byte{(p[1] & 15) * 17, (p[0] >> 4) * 17, (p[0] & 15) * 17, (p[1] >> 4) * 17}
		}
	default:
		panic("unhandled VTF packed pixel format")
	}
}

func expand5(v uint16) byte { v &= 31; return byte(v<<3 | v>>2) }
func expand6(v uint16) byte { v &= 63; return byte(v<<2 | v>>4) }
