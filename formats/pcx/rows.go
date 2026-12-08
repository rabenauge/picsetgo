package pcx

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/bitplane"
)

type rleRaster struct {
	emptyRuns int
	encoded   []byte
	expected  int
	written   int
	run       int
	value     byte
}

// expand fills the requested span, carrying an unfinished run into the next
// span. A nil destination validates the encoded raster without storing pixels.
func (r *rleRaster) expand(dst []byte, size int) error {
	for pos := 0; pos < size; {
		if r.run == 0 {
			if len(r.encoded) == 0 {
				return fmt.Errorf("PCX raster output too short: got %d bytes, need %d", r.written+pos, r.expected)
			}
			token := r.encoded[0]
			r.encoded = r.encoded[1:]
			if token < 0xc0 {
				if dst != nil {
					dst[pos] = token
				}
				pos++
				continue
			}
			if len(r.encoded) == 0 {
				return errors.New("PCX RLE run missing value byte")
			}
			r.run = int(token & 0x3f)
			if r.run == 0 {
				r.emptyRuns++
			}
			r.value = r.encoded[0]
			r.encoded = r.encoded[1:]
		}
		count := min(r.run, size-pos)
		if dst != nil {
			fillRun(dst[pos:pos+count], r.value)
		}
		r.run -= count
		pos += count
	}
	r.written += size
	return nil
}

// Fill longer PCX runs eight bytes at a time. The last word may overlap
// the preceding one when a run ends between word boundaries.
func fillRun(pixels []byte, value byte) {
	if len(pixels) < 8 {
		for i := range pixels {
			pixels[i] = value
		}
		return
	}
	word := uint64(value) * 0x0101010101010101
	binary.LittleEndian.PutUint64(pixels[len(pixels)-8:], word)
	for len(pixels) > 8 {
		binary.LittleEndian.PutUint64(pixels, word)
		pixels = pixels[8:]
	}
}

func (r *rleRaster) rows(rowSize, height int, putRow func(int, []byte)) error {
	row := make([]byte, rowSize)
	for y := range height {
		if err := r.expand(row, len(row)); err != nil {
			return err
		}
		putRow(y, row)
	}
	return nil
}

func (r *rleRaster) decodeIndexed8(pal color.Palette, width, height, rowBytes int) (*image.Paletted, error) {
	img := image.NewPaletted(image.Rect(0, 0, width, height), pal)
	if width == rowBytes {
		return img, r.expand(img.Pix, len(img.Pix))
	}
	err := r.rows(rowBytes, height, func(y int, row []byte) {
		copy(img.Pix[y*img.Stride:][:width], row)
	})
	return img, err
}

func (r *rleRaster) decodeRGB24(width, height, rowBytes int) (*image.RGBA, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	err := r.rows(3*rowBytes, height, func(y int, row []byte) {
		red := row[:width]
		green := row[rowBytes:][:width]
		blue := row[2*rowBytes:][:width]
		dst := img.Pix[y*img.Stride:][:width*4]
		for x := range width {
			pixel := dst[x*4:][:4]
			pixel[0], pixel[1], pixel[2], pixel[3] = red[x], green[x], blue[x], 255
		}
	})
	return img, err
}

func (r *rleRaster) decodePlanarIndexed(pal color.Palette, width, height, rowBytes, planes int) (*image.Paletted, error) {
	img := image.NewPaletted(image.Rect(0, 0, width, height), pal)
	err := r.rows(planes*rowBytes, height, func(y int, row []byte) {
		dst := img.Pix[y*img.Stride:][:width]
		bitplane.DecodeRow(dst, row, rowBytes, planes)
	})
	return img, err
}

func (r *rleRaster) decodePackedIndexed(pal color.Palette, width, height, rowBytes, bits int) (*image.Paletted, error) {
	img := image.NewPaletted(image.Rect(0, 0, width, height), pal)
	mask := byte((1 << bits) - 1)
	err := r.rows(rowBytes, height, func(y int, row []byte) {
		dst := img.Pix[y*img.Stride:][:width]
		for x := range dst {
			bit := x * bits
			dst[x] = (row[bit/8] >> uint(8-bits-bit%8)) & mask
		}
	})
	return img, err
}
