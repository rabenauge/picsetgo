package ktx2

import (
	"bufio"
	"compress/zlib"
	"errors"
	"fmt"
	"image"
	"io"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/rabenauge/picsetgo/internal/ddsbptc"
	"github.com/rabenauge/picsetgo/internal/imagelimit"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/texturemip"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
	"github.com/rabenauge/picsetgo/internal/texturemobile/astcblock"
)

func (h textureHeader) decodeLevel(r io.Reader, mip mipLevel, display displayMetadata) (image.Image, error) {
	encoded := &io.LimitedReader{R: r, N: mip.length}
	var raw io.Reader = encoded
	var buffered *bufio.Reader
	switch h.scheme {
	case supercompressionZstd:
		decoder, err := zstd.NewReader(encoded, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(imagelimit.MaxBytes))
		if err != nil {
			return nil, err
		}
		defer decoder.Close()
		raw = decoder
	case supercompressionZlib:
		// zlib must read through a ByteReader to leave trailing input visible.
		buffered = bufio.NewReader(encoded)
		decoder, err := zlib.NewReader(buffered)
		if err != nil {
			return nil, err
		}
		defer decoder.Close()
		raw = decoder
	}

	var img image.Image
	var err error
	if h.format.hdr() {
		img, err = h.decodeHDR(raw, mip, display)
	} else {
		img, err = h.decodeNRGBA(raw, mip, display)
	}
	if err != nil {
		return nil, err
	}

	// Reading through EOF detects excess output and verifies checksums.
	var extra [1]byte
	if n, err := io.ReadFull(raw, extra[:]); n != 0 {
		return nil, errors.New("inflated KTX2 mipmap exceeds its declared size")
	} else if err != io.EOF {
		return nil, err
	}
	if encoded.N != 0 || (buffered != nil && buffered.Buffered() != 0) {
		return nil, errors.New("KTX2 mipmap did not consume all encoded data")
	}
	return img, nil
}

func (h textureHeader) decodeNRGBA(r io.Reader, mip mipLevel, display displayMetadata) (image.Image, error) {
	w, height := mip.Width, mip.Height
	if _, err := imagelimit.Bytes(w, height, 4); err != nil {
		return nil, err
	}
	if h.vkFormat == 0 {
		return h.decodeBasis(r, mip, display)
	}
	f := h.format
	if f.mobile >= texturemobile.ASTC4x4 {
		return f.decodeASTC(r, w, height, display)
	}
	// Default display metadata preserves packed texels in file order.
	// Convert each input chunk directly into its part of the output image.
	if !f.compressed() && display.orientation == "rd" && display.swizzle == "rgba" && !display.premultiplied {
		var out *image.NRGBA
		err := readUnitChunks(r, w*height, f.bytes, func(offset int, src []byte) error {
			if out == nil {
				out = image.NewNRGBA(image.Rect(0, 0, w, height))
			}
			n := len(src) / f.bytes
			rasterconvert.ExpandRGB8(out.Pix[4*offset:4*(offset+n)], src, f.bytes, f.bgr)
			return nil
		})
		if err != nil {
			return nil, err
		}
		return out, nil
	}
	columns, rows := w, height
	blockExtent := 1
	var decodeBlock func([]byte, *[16][4]byte)
	if f.bc != "" || f.mobile != 0 {
		columns, rows = (w+3)/4, (height+3)/4
		blockExtent = 4
		if f.mobile != 0 {
			decodeBlock = f.mobile.DecodeETCBlock
		} else {
			decodeBlock = texturebc.RGBADecoder(f.bc)
		}
	}
	opaqueBC1 := h.vkFormat == 131 || h.vkFormat == 132
	redOnly := f.bc == "BC4_UNORM" || f.bc == "BC4_SNORM"
	var out *image.NRGBA
	var texels [16][4]byte
	convert := display.sampleTransform()
	put := func(x, y int, sample [4]byte) {
		sx, sy := display.position(x, y, w, height)
		*(*[4]byte)(out.Pix[out.PixOffset(sx, sy):]) = convert(sample)
	}
	if f.pvFormat != 0 {
		cols, rows := f.pvFormat.WordGrid(w, height)
		n := int64(cols * rows * f.bytes)
		// Interpolation needs neighboring words. Buffer this mip only,
		// growing with the incoming data for truncated streams.
		data, err := io.ReadAll(io.LimitReader(r, n))
		if err != nil {
			return nil, err
		}
		if int64(len(data)) != n {
			return nil, io.ErrUnexpectedEOF
		}
		out = image.NewNRGBA(image.Rect(0, 0, w, height))
		f.pvFormat.Decode(data, w, height, false, put)
		return out, nil
	}
	if err := readUnits(r, columns*rows, f.bytes, func(i int, source []byte) {
		if out == nil {
			out = image.NewNRGBA(image.Rect(0, 0, w, height))
		}
		if decodeBlock == nil {
			texels[0] = [4]byte{0, 0, 0, 255}
			copy(texels[0][:], source)
			if f.bgr {
				texels[0][0], texels[0][2] = texels[0][2], texels[0][0]
			}
		} else {
			decodeBlock(source, &texels)
		}
		x, y := i%columns*blockExtent, i/columns*blockExtent
		for dy := range min(blockExtent, height-y) {
			for dx := range min(blockExtent, w-x) {
				sample := texels[dy*blockExtent+dx]
				if opaqueBC1 {
					sample[3] = 255
				}
				if redOnly {
					// BC4 has a single red channel in Vulkan.
					sample[1], sample[2] = 0, 0
				}
				put(x+dx, y+dy, sample)
			}
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func (f pixelFormat) decodeASTC(r io.Reader, w, height int, display displayMetadata) (*image.NRGBA, error) {
	bw, bh, size := f.mobile.BlockSize()
	columns, rows := (w+bw-1)/bw, (height+bh-1)/bh
	var out *image.NRGBA
	err := readUnitChunks(r, columns*rows, size, func(index int, data []byte) error {
		if out == nil {
			out = image.NewNRGBA(image.Rect(0, 0, w, height))
		}
		for len(data) > 0 {
			bx, by := index%columns, index/columns
			x, y := bx*bw, by*bh
			dst := out.Pix[out.PixOffset(x, y):]
			if err := astcblock.Decode(data[:size], bw, bh, f.srgb, dst, out.Stride, min(w-x, bw), min(height-y, bh)); err != nil {
				return fmt.Errorf("ASTC block (%d,%d): %w", bx, by, err)
			}
			data = data[size:]
			index++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	display.applyNRGBA(out)
	return out, nil
}

func (display displayMetadata) applyNRGBA(out *image.NRGBA) {
	w, height := out.Rect.Dx(), out.Rect.Dy()
	if display.premultiplied || display.swizzle != "rgba" {
		convert := display.sampleTransform()
		for y := range height {
			row := out.Pix[y*out.Stride:][:w*4]
			for x := range w {
				p := (*[4]byte)(row[4*x:])
				*p = convert(*p)
			}
		}
	}
	rasterconvert.FlipNRGBA(out, display.orientation[0] == 'l', display.orientation[1] == 'u')
}

func (m displayMetadata) sampleTransform() func([4]byte) [4]byte {
	swizzle := m.channelMapping()
	srgb := m.srgb
	alphaFromColor := srgb && swizzle[3] < 3
	colorFromAlpha := srgb && (swizzle[0] == 3 || swizzle[1] == 3 || swizzle[2] == 3)
	return func(sample [4]byte) (dst [4]byte) {
		if m.premultiplied {
			sample = texturebc.Unpremultiply8(sample, srgb)
		}
		channels := [6]byte{sample[0], sample[1], sample[2], sample[3], 0, 255}
		// Swizzling happens after sRGB decoding. Keep output RGB
		// sRGB-encoded, and keep output alpha linear.
		dst[3] = channels[swizzle[3]]
		if alphaFromColor {
			dst[3] = byte((uint32(texturemip.Linear16(dst[3])) + 128) / 257)
		}
		if colorFromAlpha {
			channels[3] = texturemip.SRGB8(uint16(sample[3]) * 257)
		}
		for c, source := range swizzle[:3] {
			dst[c] = channels[source]
		}
		return dst
	}
}

func (h textureHeader) decodeHDR(r io.Reader, mip mipLevel, display displayMetadata) (image.Image, error) {
	w, height := mip.Width, mip.Height
	columns, rows := (w+3)/4, (height+3)/4
	swizzle := display.channelMapping()
	alphaChannel := swizzle[3]
	storeAlpha := alphaChannel != 3 && alphaChannel != 5
	bytesPerPixel := 6
	if storeAlpha {
		bytesPerPixel = 8
	}
	if _, err := imagelimit.Bytes(w, height, bytesPerPixel); err != nil {
		return nil, err
	}
	var out *FloatImage
	var texels [16][4]uint16
	signed := h.format.bc == "BC6H_SF16"
	if err := readUnits(r, columns*rows, h.format.bytes, func(i int, block []byte) {
		if out == nil {
			out = &FloatImage{FloatImage: texturebc.FloatImage{
				Rect: image.Rect(0, 0, w, height), Pix: make([]uint16, w*height*3),
			}}
			if storeAlpha {
				out.Alpha = make([]uint16, w*height)
			}
		}
		ddsbptc.DecodeBC6H(block, signed, &texels)
		x, y := i%columns*4, i/columns*4
		for dy := range min(4, height-y) {
			for dx := range min(4, w-x) {
				sample := texels[dy*4+dx]
				channels := [6]uint16{sample[0], sample[1], sample[2], 0x3c00, 0, 0x3c00}
				sx, sy := display.position(x+dx, y+dy, w, height)
				i := sy*w + sx
				for c, source := range swizzle[:3] {
					out.Pix[i*3+c] = channels[source]
				}
				if storeAlpha {
					out.Alpha[i] = channels[alphaChannel]
				}
			}
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func (m displayMetadata) channelMapping() [4]int {
	var result [4]int
	for i := range result {
		result[i] = strings.IndexByte("rgba01", m.swizzle[i])
	}
	return result
}

func (m displayMetadata) position(x, y, w, h int) (int, int) {
	if m.orientation[0] == 'l' {
		x = w - 1 - x
	}
	if m.orientation[1] == 'u' {
		y = h - 1 - y
	}
	return x, y
}

func readUnits(r io.Reader, count, unitSize int, render func(int, []byte)) error {
	return readUnitChunks(r, count, unitSize, func(offset int, data []byte) error {
		for len(data) >= unitSize {
			render(offset, data[:unitSize])
			data = data[unitSize:]
			offset++
		}
		return nil
	})
}

// readUnitChunks delivers whole texels or blocks from one reusable buffer.
// Reading a chunk before rendering avoids a pixel allocation on a missing level.
func readUnitChunks(r io.Reader, count, unitSize int, render func(int, []byte) error) error {
	chunkSize := min(count, (32*1024)/unitSize)
	chunk := make([]byte, chunkSize*unitSize)
	for offset := 0; offset < count; {
		units := min(chunkSize, count-offset)
		data := chunk[:units*unitSize]
		if _, err := io.ReadFull(r, data); err != nil {
			return err
		}
		if err := render(offset, data); err != nil {
			return err
		}
		offset += units
	}
	return nil
}
