package tim2

import (
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// DecodeConfig reads the first TIM2 picture header without reading raster data.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, 16)
	if err != nil {
		return image.Config{}, err
	}
	if !(Decoder{}).Match(b) || b[4] != 4 || b[5] > 1 || binary.LittleEndian.Uint16(b[6:8]) == 0 {
		return image.Config{}, errors.New("invalid or unsupported TIM2 file header")
	}
	alignment := 16
	if b[5] == 1 {
		alignment = 128
	}
	if _, err := io.CopyN(io.Discard, r, int64(alignment-16)); err != nil {
		return image.Config{}, err
	}
	b, err = imagereader.Header(r, 48)
	if err != nil {
		return image.Config{}, err
	}
	total := uint64(binary.LittleEndian.Uint32(b[:4]))
	p := pictureHeader{
		headerSize: int(binary.LittleEndian.Uint16(b[12:14])),
		colors:     int(binary.LittleEndian.Uint16(b[14:16])),
		format:     b[16], mipmaps: b[17], clutType: b[18], imageType: b[19],
		width: int(binary.LittleEndian.Uint16(b[20:22])), height: int(binary.LittleEndian.Uint16(b[22:24])),
	}
	imageSize, clutSize := uint64(binary.LittleEndian.Uint32(b[8:12])), uint64(binary.LittleEndian.Uint32(b[4:8]))
	if p.headerSize < 48 || uint64(p.headerSize)+imageSize+clutSize != total || uint64(p.headerSize)%uint64(alignment) != 0 || imageSize%uint64(alignment) != 0 || clutSize%uint64(alignment) != 0 || imageSize > imagelimit.MaxBytes || clutSize > imagelimit.MaxBytes {
		return image.Config{}, errors.New("invalid TIM2 picture sizes or alignment")
	}
	p.imageSize, p.clutSize = int(imageSize), int(clutSize)
	extra, err := imagereader.Header(r, p.headerSize-48)
	if err != nil {
		return image.Config{}, err
	}
	p.data = append(b, extra...)
	if err := p.validateImage(); err != nil {
		return image.Config{}, err
	}
	if p.imageType < 4 {
		if p.clutType != 0 || p.colors != 0 || p.clutSize != 0 {
			return image.Config{}, errors.New("direct-color TIM2 picture must not contain a CLUT")
		}
	} else {
		kind := p.clutType & 63
		paletteSize := 16
		if p.imageType == 5 {
			paletteSize = 256
		}
		compound, csm2 := p.clutType&0x40 != 0, p.clutType&0x80 != 0
		if kind < 1 || kind > 3 || (compound && (csm2 || p.imageType != 4)) || p.colors == 0 || p.colors%paletteSize != 0 || (compound && p.colors%32 != 0) || p.colors*(int(kind)+1) > p.clutSize {
			return image.Config{}, errors.New("invalid TIM2 CLUT header")
		}
	}
	if _, err := imagelimit.Bytes(p.width, p.height, 4); err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.NRGBAModel, Width: p.width, Height: p.height}, nil
}
