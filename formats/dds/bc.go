package dds

import (
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/ddsbptc"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

func blockSize(compression string) (int, error) {
	switch compression {
	case "DXT1", "BC4_UNORM", "BC4_SNORM":
		return 8, nil
	case "DXT2", "DXT3", "DXT4", "DXT5", "BC5_UNORM", "BC5_SNORM", "BC6H_UF16", "BC6H_SF16", "BC7":
		return 16, nil
	default:
		return 0, fmt.Errorf("unsupported DDS compression %q", compression)
	}
}

// Entries select logical R, G and B from the stored BC3 channels.
// Index 4 supplies zero for the missing blue channel of two-component maps.
var legacyDXT5Channels = map[string][3]int{
	"xGBR": {3, 1, 2}, "RXGB": {3, 1, 2},
	"RxBG": {0, 3, 2}, "GRXB": {0, 3, 2},
	"RBxG": {0, 3, 1},
	"xRBG": {1, 3, 2}, "GXRB": {1, 3, 2},
	"RGxB": {0, 1, 3}, "BRGX": {0, 1, 3},
	"xGxR": {3, 1, 4}, "A2D5": {3, 1, 4},
}

func (header textureHeader) decodeCompressed(src *surfaceData, mip mipSurface) (image.Image, error) {
	w, h, size, compression := mip.Width, mip.Height, header.blockSize, header.compression
	switch compression {
	case "DXT2":
		compression = "DXT3" // Same BC2 blocks, with premultiplied samples.
	case "DXT4":
		compression = "DXT5" // Same BC3 blocks, with premultiplied samples.
	case "BC6H_UF16", "BC6H_SF16":
		if _, err := imagelimit.Bytes(w, h, 6); err != nil {
			return nil, err
		}
		signed := compression == "BC6H_SF16"
		half, err := renderBlocks(src, w, h, size, 3, func(block []byte, texels *[16][4]uint16) {
			ddsbptc.DecodeBC6H(block, signed, texels)
		})
		if err != nil {
			return nil, err
		}
		return &FloatImage{Rect: image.Rect(0, 0, w, h), Pix: half}, nil
	}
	decode := texturebc.RGBADecoder(compression)
	if channels, ok := legacyDXT5Channels[header.legacyFourCC]; ok {
		decodeBC3 := decode
		decode = func(block []byte, texels *[16][4]byte) {
			decodeBC3(block, texels)
			for i, p := range texels {
				stored := [5]byte{p[0], p[1], p[2], p[3], 0}
				texels[i] = [4]byte{stored[channels[0]], stored[channels[1]], stored[channels[2]], 255}
			}
		}
	}
	pix, err := renderBlocks(src, w, h, size, 4, decode)
	if err != nil {
		return nil, err
	}
	return &image.NRGBA{Rect: image.Rect(0, 0, w, h), Pix: pix, Stride: 4 * w}, nil
}

// renderBlocks copies complete 4x4 blocks into the selected mipmap and clips
// any padded texels at its right or bottom edge.
func renderBlocks[T byte | uint16](src *surfaceData, w, h, size, channels int, decode func([]byte, *[16][4]T)) ([]T, error) {
	var out []T
	var texels [16][4]T
	columns := (w + 3) / 4
	for y := 0; y < h; y += 4 {
		for column := 0; column < columns; {
			count := min(columns-column, maxReadChunk/size)
			data, err := src.take(count * size)
			if err != nil {
				return nil, err
			}
			if out == nil {
				out = make([]T, w*h*channels)
			}
			for range count {
				x := column * 4
				decode(data[:size], &texels)
				data = data[size:]
				width := min(4, w-x)
				for dy := range min(4, h-y) {
					offset := ((y+dy)*w + x) * channels
					dst := out[offset : offset+width*channels]
					row := texels[dy*4:][:width]
					if width == 4 && channels == 4 {
						copy(dst[0:4], row[0][:])
						copy(dst[4:8], row[1][:])
						copy(dst[8:12], row[2][:])
						copy(dst[12:16], row[3][:])
						continue
					}
					for _, pixel := range row {
						copy(dst[:channels], pixel[:channels])
						dst = dst[channels:]
					}
				}
				column++
			}
		}
	}
	return out, nil
}
