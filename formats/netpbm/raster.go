package netpbm

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"strconv"
)

func (h SampleHeader) sampleSize() int {
	if h.SampleType == "float32" {
		return 4
	}
	if h.SampleType == "float16" || h.MaxSampleValue > 255 {
		return 2
	}
	return 1
}

func (h SampleHeader) bitmapRowBytes() int { return (h.Width-1)/8 + 1 }

func bitmapSample(row []byte, x int) uint16 {
	return uint16((row[x/8] >> uint(7-x%8)) & 1)
}

// integerRasterSample reads an integer from an already-sized raw raster.
func integerRasterSample(data []byte, size, maxval int) (uint16, error) {
	v := uint16(data[0])
	if size == 2 {
		v = binary.BigEndian.Uint16(data)
	}
	if int(v) > maxval {
		return 0, invalidSample("sample exceeds maxval")
	}
	return v, nil
}

func decodePlainRaster(body []byte, h SampleHeader) (image.Image, error) {
	return renderIntegerRaster(h, func() (uint16, error) {
		for len(body) > 0 {
			if importSpace(body[0], false) {
				body = body[1:]
				continue
			}
			if body[0] != '#' {
				break
			}
			end := bytes.IndexByte(body, '\n')
			if end < 0 {
				return 0, io.EOF
			}
			body = body[end+1:]
		}
		if len(body) == 0 {
			return 0, io.EOF
		}
		end := 0
		for end < len(body) && !importSpace(body[end], false) && body[end] != '#' {
			end++
		}
		token := body[:end]
		body = body[end:]
		v, err := strconv.Atoi(string(token))
		if err != nil || v < 0 || v > h.MaxSampleValue || (h.magic == "P1" && len(token) != 1) {
			return 0, fmt.Errorf("invalid NetPBM sample %q (maxval %d)", token, h.MaxSampleValue)
		}
		return uint16(v), nil
	})
}

func decodeRawRaster(body []byte, h SampleHeader) (image.Image, error) {
	length := h.rawBytes() // Checked by readImportHeader.
	if h.magic != "P7" {
		if len(body) > 0 && body[0] == '#' {
			end := bytes.IndexByte(body, '\n')
			if end < 0 {
				return nil, io.ErrUnexpectedEOF
			}
			body = body[end:]
		}
		if len(body) == 0 || !importSpace(body[0], false) {
			return nil, invalidSample("missing raster separator")
		}
		// The separator is one byte. Subsequent whitespace can be raster data.
		body = body[1:]
	}
	if len(body) < length {
		return nil, fmt.Errorf("truncated %s raster: got %d bytes, need %d", h.magic, len(body), length)
	}
	if h.magic == "P4" {
		img := image.NewGray(image.Rect(0, 0, h.Width, h.Height))
		stride := h.bitmapRowBytes()
		for y := range h.Height {
			row := body[y*stride : (y+1)*stride]
			for x := range h.Width {
				img.Pix[y*img.Stride+x] = 255 * byte(1-bitmapSample(row, x))
			}
		}
		return img, nil
	}
	if h.MaxSampleValue == 255 {
		return decodeByteRaster(body[:length], h), nil
	}

	// Full-range PGM and PPM need no scaling. Their samples use the same
	// byte order as Gray16 and RGBA64.
	if h.MaxSampleValue == 65535 {
		bounds := image.Rect(0, 0, h.Width, h.Height)
		switch h.magic {
		case "P5":
			img := image.NewGray16(bounds)
			copy(img.Pix, body[:length])
			return img, nil
		case "P6":
			img := image.NewRGBA64(bounds)
			for i := 0; i < len(img.Pix); i += 8 {
				pixel := img.Pix[i:][:8]
				copy(pixel[:6], body[:6])
				pixel[6], pixel[7] = 255, 255
				body = body[6:]
			}
			return img, nil
		}
	}

	size := h.sampleSize()
	return renderIntegerRaster(h, func() (uint16, error) {
		v, err := integerRasterSample(body, size, h.MaxSampleValue)
		body = body[size:]
		return v, err
	})
}

func decodeByteRaster(body []byte, h SampleHeader) image.Image {
	bounds := image.Rect(0, 0, h.Width, h.Height)
	switch h.Channels {
	case 1:
		img := image.NewGray(bounds)
		copy(img.Pix, body)
		return img
	case 2:
		img := image.NewNRGBA(bounds)
		for dst := range h.Width * h.Height {
			gray, alpha := body[2*dst], body[2*dst+1]
			pixel := img.Pix[4*dst : 4*dst+4]
			pixel[0], pixel[1], pixel[2], pixel[3] = gray, gray, gray, alpha
		}
		return img
	case 3:
		img := image.NewRGBA(bounds)
		for dst := range h.Width * h.Height {
			pixel := img.Pix[4*dst : 4*dst+4]
			copy(pixel[:3], body[3*dst:3*dst+3])
			pixel[3] = 255
		}
		return img
	default: // RGBA PAM.
		img := image.NewNRGBA(bounds)
		copy(img.Pix, body)
		return img
	}
}

func renderIntegerRaster(h SampleHeader, read func() (uint16, error)) (image.Image, error) {
	bounds := image.Rect(0, 0, h.Width, h.Height)
	var img image.Image
	var pix []byte
	switch h.importColorModel() {
	case color.GrayModel:
		dst := image.NewGray(bounds)
		img, pix = dst, dst.Pix
	case color.Gray16Model:
		dst := image.NewGray16(bounds)
		img, pix = dst, dst.Pix
	case color.RGBAModel:
		dst := image.NewRGBA(bounds)
		img, pix = dst, dst.Pix
	case color.RGBA64Model:
		dst := image.NewRGBA64(bounds)
		img, pix = dst, dst.Pix
	case color.NRGBAModel:
		dst := image.NewNRGBA(bounds)
		img, pix = dst, dst.Pix
	case color.NRGBA64Model:
		dst := image.NewNRGBA64(bounds)
		img, pix = dst, dst.Pix
	}

	components := 1
	if h.Channels > 1 {
		components = 4
	}
	maxval := uint32(h.MaxSampleValue)
	wide := h.import16Bit()
	for range h.Width * h.Height {
		values := [4]uint16{3: uint16(maxval)}
		for c := range h.Channels {
			v, err := read()
			if err != nil {
				return nil, err
			}
			values[c] = v
		}
		if h.magic == "P1" {
			values[0] = 1 - values[0]
		} else if h.Channels == 2 {
			values = [4]uint16{values[0], values[0], values[0], values[1]}
		}
		switch {
		case maxval == 255:
			for _, sample := range values[:components] {
				pix[0] = byte(sample)
				pix = pix[1:]
			}
		case wide:
			for _, sample := range values[:components] {
				// uint32 can hold 65535 squared on all supported targets.
				binary.BigEndian.PutUint16(pix, uint16(uint32(sample)*65535/maxval))
				pix = pix[2:]
			}
		default:
			for _, sample := range values[:components] {
				pix[0] = uint8(uint32(sample) * 255 / maxval)
				pix = pix[1:]
			}
		}
	}
	return img, nil
}
