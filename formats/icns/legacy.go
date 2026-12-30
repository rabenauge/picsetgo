package icns

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/icnsfile"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

func applyMask(pix, mask8, mask1 []byte) {
	for i := 0; i < len(pix)/4; i++ {
		alpha := uint8(255)
		if mask8 != nil {
			alpha = mask8[i]
		} else if mask1 != nil && !bitSet(mask1, i) {
			alpha = 0
		}
		pix[i*4+3] = alpha
	}
}

func bitSet(data []byte, i int) bool { return data[i/8]&(0x80>>(i%8)) != 0 }

func decodeRGB(e icnsfile.Element, masks icnsfile.MaskSet) (image.Image, error) {
	pix := image.NewNRGBA(image.Rect(0, 0, e.Width, e.Height))
	data := e.Data
	// The 128-pixel RLE variant has a four-byte prefix. A full-size
	// interleaved xRGB payload can instead start directly with pixels.
	if e.Kind == "it32" && len(data) != len(pix.Pix) {
		if len(data) < 4 {
			return nil, errors.New("truncated ICNS 128-pixel RGB header")
		}
		data = data[4:]
	}

	mask8, mask1 := masks.Alpha(e.Width, e.Height)
	if len(data) == len(pix.Pix) {
		// xRGB stores a reserved byte followed by R, G and B.
		for i := 0; i < len(data); i += 4 {
			rgb := binary.LittleEndian.Uint32(data[i:]) >> 8
			binary.LittleEndian.PutUint32(pix.Pix[i:], rgb|0xff000000)
		}
		if mask8 == nil && mask1 == nil {
			return pix, nil
		}
	} else if err := unpackChannels(pix.Pix, data, []int{0, 1, 2}); err != nil {
		if len(data) != len(pix.Pix)/4*3 {
			return nil, err
		}
		rasterconvert.OpaqueRGBRow(pix.Pix, data, 3, 0, 1, 2)
	}
	applyMask(pix.Pix, mask8, mask1)
	return pix, nil
}

func decodeIndexed(e icnsfile.Element, masks icnsfile.MaskSet) (image.Image, error) {
	count := e.Width * e.Height
	mask8, mask1 := masks.Alpha(e.Width, e.Height)
	pix := image.NewNRGBA(image.Rect(0, 0, e.Width, e.Height))
	switch e.Encoding {
	case icnsfile.Monochrome:
		length := count / 8
		if e.Kind != "ICON" {
			length *= 2
		}
		if len(e.Data) != length {
			return nil, errors.New("incorrect ICNS icnsfile.Monochrome rendition length")
		}
		if e.Kind != "ICON" {
			mask8, mask1 = nil, e.Data[count/8:]
		}
		for i := 0; i < count; i++ {
			if !bitSet(e.Data, i) {
				copy(pix.Pix[i*4:], []byte{255, 255, 255})
			}
		}
	case icnsfile.Indexed4:
		if len(e.Data) != count/2 {
			return nil, errors.New("incorrect ICNS 4-bit rendition length")
		}
		for i, pair := range e.Data {
			setRGB(pix.Pix[i*8:], palette4[pair>>4])
			setRGB(pix.Pix[i*8+4:], palette4[pair&0xf])
		}
	case icnsfile.Indexed8:
		if len(e.Data) != count {
			return nil, errors.New("incorrect ICNS 8-bit rendition length")
		}
		for i, index := range e.Data {
			setRGB(pix.Pix[i*4:], palette8[index])
		}
	}
	applyMask(pix.Pix, mask8, mask1)
	return pix, nil
}

func setRGB(dst []byte, c color.RGBA) { dst[0], dst[1], dst[2] = c.R, c.G, c.B }

// Macintosh system icon palette, with white at index 0 and black at the end.
var palette4 = [16]color.RGBA{
	{255, 255, 255, 255}, {252, 243, 5, 255}, {255, 100, 2, 255}, {221, 8, 6, 255},
	{242, 8, 132, 255}, {70, 0, 165, 255}, {0, 0, 212, 255}, {2, 171, 234, 255},
	{31, 183, 20, 255}, {0, 100, 17, 255}, {86, 44, 5, 255}, {144, 113, 58, 255},
	{192, 192, 192, 255}, {128, 128, 128, 255}, {64, 64, 64, 255}, {0, 0, 0, 255},
}

var palette8 = func() [256]color.RGBA {
	var pal [256]color.RGBA
	for i := range pal {
		pal[i] = systemIconColor(byte(i))
	}
	return pal
}()

func systemIconColor(index uint8) color.RGBA {
	if index < 215 {
		return color.RGBA{R: 255 - index/36*51, G: 255 - (index/6)%6*51, B: 255 - index%6*51, A: 255}
	}
	if index == 255 {
		return color.RGBA{A: 255}
	}
	index -= 215
	ramp := [...]uint8{238, 221, 187, 170, 136, 119, 85, 68, 34, 17}
	v := ramp[index%10]
	switch index / 10 {
	case 0:
		return color.RGBA{R: v, A: 255}
	case 1:
		return color.RGBA{G: v, A: 255}
	case 2:
		return color.RGBA{B: v, A: 255}
	default:
		return color.RGBA{R: v, G: v, B: v, A: 255}
	}
}
