package tim2

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type pictureHeader struct {
	headerSize, imageSize, clutSize, colors int
	width, height                           int
	format, mipmaps, imageType, clutType    byte
	tex0, tex1                              uint64
	regs, texClut                           uint32
	data                                    []byte
}

// readPicture bounds all declared regions before converting 32-bit lengths
// to int, including on 32-bit hosts. The three sizes already include padding.
func readPicture(data []byte, alignment int) (pictureHeader, int, error) {
	var p pictureHeader
	if len(data) < 48 {
		return p, 0, errors.New("truncated TIM2 picture header")
	}
	total := uint64(binary.LittleEndian.Uint32(data))
	if total > uint64(len(data)) {
		return p, 0, errors.New("truncated TIM2 picture data")
	}
	if total < 48 {
		return p, 0, errors.New("invalid TIM2 picture size")
	}
	headerSize := uint64(binary.LittleEndian.Uint16(data[12:14]))
	imageSize := uint64(binary.LittleEndian.Uint32(data[8:12]))
	clutSize := uint64(binary.LittleEndian.Uint32(data[4:8]))
	if headerSize < 48 {
		return p, 0, errors.New("TIM2 picture header is smaller than 48 bytes")
	}
	if headerSize+imageSize+clutSize != total {
		return p, 0, errors.New("TIM2 picture sizes do not add up to total size")
	}
	for _, size := range []uint64{headerSize, imageSize, clutSize} {
		if size%uint64(alignment) != 0 {
			return p, 0, errors.New("TIM2 picture sizes violate file alignment")
		}
	}
	p.headerSize, p.imageSize, p.clutSize = int(headerSize), int(imageSize), int(clutSize)
	p.colors = int(binary.LittleEndian.Uint16(data[14:16]))
	p.format, p.mipmaps, p.clutType, p.imageType = data[16], data[17], data[18], data[19]
	p.width, p.height = int(binary.LittleEndian.Uint16(data[20:22])), int(binary.LittleEndian.Uint16(data[22:24]))
	p.tex0, p.tex1 = binary.LittleEndian.Uint64(data[24:32]), binary.LittleEndian.Uint64(data[32:40])
	p.regs, p.texClut = binary.LittleEndian.Uint32(data[40:44]), binary.LittleEndian.Uint32(data[44:48])
	p.data = data[:int(total)]
	return p, int(total), nil
}

func rasterBytes(width, height int, imageType byte) (int, error) {
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return 0, err
	}
	switch imageType {
	case 1, 2, 3:
		return imagelimit.Bytes(pixels, int(imageType)+1)
	case 4:
		return (pixels + 1) / 2, nil
	case 5:
		return pixels, nil
	default:
		return 0, fmt.Errorf("unsupported TIM2 image type %d", imageType)
	}
}

func (p pictureHeader) validateImage() error {
	if p.format != 0 {
		return fmt.Errorf("unsupported TIM2 picture format %d", p.format)
	}
	if p.mipmaps < 1 || p.mipmaps > 7 {
		return fmt.Errorf("unsupported TIM2 mipmap count %d", p.mipmaps)
	}
	needed, err := rasterBytes(p.width, p.height, p.imageType)
	if err != nil {
		return err
	}
	widthFactor := 1
	if p.imageType == 4 {
		widthFactor = 4
	} else if p.imageType == 5 {
		widthFactor = 2
	}
	levelFactor := 1 << (p.mipmaps - 1)
	if p.width%(widthFactor*levelFactor) != 0 {
		return errors.New("TIM2 width incompatible with indexed packing or mipmap levels")
	}
	if needed > p.imageSize {
		return errors.New("truncated TIM2 image data for declared dimensions")
	}
	if p.mipmaps == 1 {
		return nil
	}
	mipmapHeaderSize := (16 + int(p.mipmaps)*4 + 15) &^ 15
	if p.headerSize < 48+mipmapHeaderSize {
		return errors.New("truncated TIM2 mipmap header")
	}
	var sum uint64
	for level := 0; level < int(p.mipmaps); level++ {
		size := uint64(binary.LittleEndian.Uint32(p.data[64+level*4:]))
		levelBytes, err := rasterBytes(p.width>>level, p.height>>level, p.imageType)
		if err != nil {
			return fmt.Errorf("TIM2 mipmap %d: %w", level, err)
		}
		if size%16 != 0 || size < uint64(levelBytes) {
			return fmt.Errorf("invalid TIM2 mipmap %d size %d", level, size)
		}
		sum += size
	}
	if sum != uint64(p.imageSize) {
		return errors.New("TIM2 mipmap sizes do not add up to image size")
	}
	return nil
}
