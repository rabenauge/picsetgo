// Package jpeg2000 shares JPEG 2000 decoding between image containers.
package jpeg2000

import (
	"bytes"
	"errors"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	codec "github.com/mrjoshuak/go-jpeg2000"
)

const (
	JP2Signature = "\x00\x00\x00\x0cjP  \r\n\x87\n"
	J2KSignature = "\xff\x4f\xff\x51"
)

// Header holds dimensions and channel information for supported images.
type Header struct {
	Width, Height, Components, BitDepth int
	associated                          bool
}

// Inspect validates the image and channel headers before pixel decoding.
func Inspect(data []byte) (Header, error) {
	if _, err := imagelimit.Bytes(len(data)); err != nil {
		return Header{}, err
	}
	m, err := codec.DecodeMetadata(bytes.NewReader(data))
	if err != nil {
		return Header{}, err
	}
	if err := imagelimit.Dimensions(m.Width, m.Height); err != nil {
		return Header{}, err
	}
	if m.NumComponents < 1 || m.NumComponents > 4 || len(m.BitsPerComponent) != m.NumComponents || len(m.Signed) != m.NumComponents {
		return Header{}, fmt.Errorf("unsupported JPEG 2000 component count %d", m.NumComponents)
	}
	if _, err := imagelimit.Bytes(m.Width, m.Height, m.NumComponents, 16); err != nil {
		return Header{}, err
	}
	depth := m.BitsPerComponent[0]
	for i, p := range m.BitsPerComponent {
		if p != depth || p < 1 || p > 16 || m.Signed[i] {
			return Header{}, errors.New("JPEG 2000 requires unsigned components of equal precision up to 16 bits")
		}
	}
	associated := false
	if m.Format != codec.FormatJ2K {
		switch m.ColorSpace {
		case codec.ColorSpaceGray:
			if m.NumComponents > 2 {
				return Header{}, errors.New("unsupported grayscale JP2 channel layout")
			}
		case codec.ColorSpaceSRGB:
			if m.NumComponents < 3 {
				return Header{}, errors.New("unsupported RGB JP2 channel layout")
			}
		default:
			return Header{}, fmt.Errorf("unsupported JP2 color space %d", m.ColorSpace)
		}
		associated, err = jp2Channels(data, m.NumComponents)
		if err != nil {
			return Header{}, err
		}
	}
	return Header{Width: m.Width, Height: m.Height, Components: m.NumComponents, BitDepth: depth, associated: associated}, nil
}

// Decode reconstructs pixels from the same JPEG 2000 data used by Inspect.
func (h Header) Decode(data []byte) (image.Image, error) {
	// The plane API exposes the reconstructed integer samples before the
	// backend's RGBA conversion, preserving straight alpha and full 16-bit values.
	raw, err := codec.DecodeFloat(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return render(raw, h.BitDepth, h.associated), nil
}
