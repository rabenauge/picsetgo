package blp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func decodeJPEG(shared, payload []byte, width, height, alphaDepth int) (*image.NRGBA, error) {
	stream := func() io.Reader {
		return io.MultiReader(bytes.NewReader(shared), bytes.NewReader(payload))
	}
	cfg, err := jpeg.DecodeConfig(stream())
	if err != nil {
		return nil, fmt.Errorf("blp: JPEG header: %w", err)
	}
	if cfg.Width != width || cfg.Height != height {
		return nil, fmt.Errorf("blp: JPEG dimensions %dx%d differ from mipmap %dx%d", cfg.Width, cfg.Height, width, height)
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return nil, fmt.Errorf("blp: JPEG dimensions: %w", err)
	}
	input := stream()
	if cfg.ColorModel == color.CMYKModel {
		if _, err := imagelimit.Add(len(shared), len(payload)); err != nil {
			return nil, fmt.Errorf("blp: JPEG size: %w", err)
		}
		data := payload
		if len(shared) != 0 {
			data = bytes.Join([][]byte{shared, payload}, nil)
		}
		input, err = rawComponentJPEG(data)
		if err != nil {
			return nil, err
		}
	}
	src, err := jpeg.Decode(input)
	if err != nil {
		return nil, fmt.Errorf("blp: JPEG mipmap: %w", err)
	}
	if cmyk, ok := src.(*image.CMYK); ok {
		// With transform zero, image/jpeg gives us the four decoded sample
		// planes interleaved, with Adobe's CMYK inversion applied. Undo it
		// and reorder Blizzard's BGRA components in the existing buffer.
		pix := cmyk.Pix
		for i := 0; i < len(pix); i += 4 {
			pix[i], pix[i+1], pix[i+2] = ^pix[i+2], ^pix[i+1], ^pix[i]
			if alphaDepth == 0 {
				pix[i+3] = 255
			} else {
				pix[i+3] = ^pix[i+3]
			}
		}
		return &image.NRGBA{Pix: pix, Stride: cmyk.Stride, Rect: cmyk.Rect}, nil
	}

	// Three-component BLP JPEGs use ordinary JPEG color conversion and
	// store the resulting colors in BGR order. They have no alpha plane.
	dst := image.NewNRGBA(src.Bounds())
	draw.Draw(dst, dst.Rect, src, src.Bounds().Min, draw.Src)
	for i := 0; i < len(dst.Pix); i += 4 {
		dst.Pix[i], dst.Pix[i+2] = dst.Pix[i+2], dst.Pix[i]
	}
	return dst, nil
}

// image/jpeg requires Adobe APP14 metadata to decode four components. Supply
// transform zero immediately before EOI so earlier markers cannot trigger a
// YCCK conversion. Skip length-delimited metadata and stuffed entropy bytes
// when locating EOI, which can occur before padding at the end of a mipmap.
func rawComponentJPEG(data []byte) (io.Reader, error) {
	const adobeAndEOI = "\xff\xee\x00\x0eAdobe\x00\x64\x00\x00\x00\x00\x00\xff\xd9"
	for pos := 2; pos < len(data); {
		off := bytes.IndexByte(data[pos:], 0xff)
		if off < 0 {
			break
		}
		pos += off + 1
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos == len(data) {
			break
		}
		marker := data[pos]
		pos++
		if marker == 0xd9 {
			return io.MultiReader(bytes.NewReader(data[:pos-2]), strings.NewReader(adobeAndEOI)), nil
		}
		if marker == 0 || (marker >= 0xd0 && marker <= 0xd7) {
			continue
		}
		if len(data)-pos < 2 {
			break
		}
		n := int(binary.BigEndian.Uint16(data[pos:]))
		if n < 2 || n > len(data)-pos {
			return nil, fmt.Errorf("blp: invalid JPEG marker length %d", n)
		}
		pos += n
	}
	return nil, fmt.Errorf("blp: JPEG mipmap missing end marker")
}
