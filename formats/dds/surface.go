package dds

import (
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/ddsfile"
)

const maxReadChunk = 32 * 1024

// surfaceData hands the renderer either a view into an existing pixel payload
// or a reusable buffer filled from the stream.
type surfaceData struct {
	data    []byte
	reader  io.Reader
	scratch []byte
}

func (src *surfaceData) take(size int) ([]byte, error) {
	if src.reader == nil {
		row := src.data[:size]
		src.data = src.data[size:]
		return row, nil
	}
	if cap(src.scratch) < size {
		src.scratch = make([]byte, size)
	}
	row := src.scratch[:size]
	_, err := ddsfile.ReadFull(src.reader, row)
	return row, err
}

func (src *surfaceData) skip(size int) error {
	if src.reader == nil {
		src.data = src.data[size:]
		return nil
	}
	for size > 0 {
		n := min(size, maxReadChunk)
		if _, err := src.take(n); err != nil {
			return err
		}
		size -= n
	}
	return nil
}

func (h textureHeader) decodeSurface(src *surfaceData, mip mipSurface) (image.Image, error) {
	if h.blockSize != 0 {
		return h.decodeCompressed(src, mip)
	}
	if f := h.dx10.pixels; f.decode != nil {
		return f.decode(src, mip, h.dx10.dxgiFormat, h.dx10.miscFlags2&7)
	}
	if h.legacyChannel != "" {
		return h.decodeChannels(src, mip)
	}
	return decodeRGB(src, mip, h.bitsPerPixel/8, h.masks)
}

// readTexelRows supplies complete pixels in bounded chunks and skips row padding.
func readTexelRows(src *surfaceData, mip mipSurface, bytesPerPixel int, consume func(start int, pixels []byte)) error {
	for y := range mip.Height {
		for x := 0; x < mip.Width; {
			count := min(mip.Width-x, maxReadChunk/bytesPerPixel)
			data, err := src.take(count * bytesPerPixel)
			if err != nil {
				return err
			}
			consume(y*mip.Width+x, data)
			x += count
		}
		if err := src.skip(mip.stride - mip.Width*bytesPerPixel); err != nil {
			return err
		}
	}
	return nil
}
