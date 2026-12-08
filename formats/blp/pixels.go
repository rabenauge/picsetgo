package blp

import (
	"encoding/binary"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

func rasterSize(encoding string, width, height, alphaDepth int) (int, error) {
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return 0, err
	}
	switch encoding {
	case "Paletted":
		switch alphaDepth {
		case 0, 1, 4, 8:
			return imagelimit.Add(pixels, (pixels*alphaDepth+7)/8)
		default:
			return 0, fmt.Errorf("unsupported BLP palette alpha depth %d", alphaDepth)
		}
	case "BGRA":
		return imagelimit.Bytes(pixels, 4)
	case "DXT1":
		return imagelimit.Bytes((width+3)/4, (height+3)/4, 8)
	case "DXT3", "DXT5", "BC5":
		return imagelimit.Bytes((width+3)/4, (height+3)/4, 16)
	default:
		return 0, fmt.Errorf("unsupported BLP raster encoding %q", encoding)
	}
}

func decodeRaster(encoding string, palette, payload []byte, width, height, alphaDepth int) (*image.NRGBA, error) {
	size, err := rasterSize(encoding, width, height, alphaDepth)
	if err != nil {
		return nil, err
	}
	if len(payload) < size {
		return nil, fmt.Errorf("short BLP %s mipmap: got %d bytes, need %d", encoding, len(payload), size)
	}
	if encoding == "Paletted" && len(palette) < 256*4 {
		return nil, fmt.Errorf("short BLP palette: got %d bytes, need 1024", len(palette))
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	switch encoding {
	case "Paletted":
		count := width * height
		alpha := payload[count:]
		var colors [256]uint32
		for i := range colors {
			p := palette[4*i:]
			colors[i] = uint32(p[2]) | uint32(p[1])<<8 | uint32(p[0])<<16
		}
		for i, index := range payload[:count] {
			a := byte(255)
			switch alphaDepth {
			case 1:
				a = (alpha[i/8] >> (i % 8) & 1) * 255
			case 4:
				a = (alpha[i/2] >> (4 * (i % 2)) & 15) * 17
			case 8:
				a = alpha[i]
			}
			dst := img.Pix[i*4 : i*4+4]
			binary.LittleEndian.PutUint32(dst, colors[index]|uint32(a)<<24)
		}
	case "BGRA":
		for i := 0; i < size; i += 4 {
			src, dst := payload[i:i+4], img.Pix[i:i+4]
			dst[0], dst[1], dst[2], dst[3] = src[2], src[1], src[0], src[3]
		}
	default:
		decodeBlocks(img, encoding, payload, alphaDepth)
	}
	return img, nil
}

func decodeBlocks(img *image.NRGBA, encoding string, data []byte, alphaDepth int) {
	blockSize := 16
	if encoding == "DXT1" {
		blockSize = 8
	}
	if encoding == "BC5" {
		encoding = "BC5_UNORM"
	}
	decode := texturebc.RGBADecoder(encoding)
	opaqueDXT1 := encoding == "DXT1" && alphaDepth == 0
	width, height := img.Rect.Dx(), img.Rect.Dy()
	var texels [16][4]byte
	for y := 0; y < height; y += 4 {
		for x := 0; x < width; x += 4 {
			decode(data[:blockSize], &texels)
			data = data[blockSize:]
			for dy := range min(4, height-y) {
				cols := min(4, width-x)
				dst := img.Pix[(y+dy)*img.Stride+4*x:][:4*cols]
				for dx := range cols {
					pixel := texels[dy*4+dx]
					if opaqueDXT1 {
						pixel[3] = 255
					}
					copy(dst[dx*4:dx*4+4], pixel[:])
				}
			}
		}
	}
}
