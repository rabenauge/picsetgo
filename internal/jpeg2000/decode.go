// Package jpeg2000 shares JPEG 2000 decoding between image containers.
package jpeg2000

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"sync"

	codec "github.com/mrjoshuak/go-jpeg2000"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	JP2Signature = "\x00\x00\x00\x0cjP  \r\n\x87\n"
	J2KSignature = "\xff\x4f\xff\x51"
)

// ErrWorkspace indicates that the plane reconstruction exceeds the codec budget.
var ErrWorkspace = errors.New("JPEG 2000 workspace limit exceeded")

// Header holds dimensions and channel information for supported images.
type Header struct {
	Width, Height, Components, BitDepth int
	associated, standard                bool
	resolutions                         int
	YCbCr                               bool
}

// Inspect validates the image and channel headers before pixel decoding.
func Inspect(data []byte) (Header, error) {
	if _, err := imagelimit.Bytes(len(data)); err != nil {
		return Header{}, err
	}
	m, err := Metadata(data)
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
		return Header{}, errors.Join(ErrWorkspace, err)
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
		case codec.ColorSpaceSRGB, codec.ColorSpaceSYCC:
			if m.NumComponents < 3 {
				return Header{}, errors.New("unsupported color JP2 channel layout")
			}
		default:
			return Header{}, fmt.Errorf("unsupported JP2 color space %d", m.ColorSpace)
		}
		associated, err = jp2Channels(data, m.NumComponents)
		if err != nil {
			return Header{}, err
		}
	}
	hdr := Header{
		Width: m.Width, Height: m.Height, Components: m.NumComponents, BitDepth: depth,
		associated: associated, standard: standardBlocks(data), YCbCr: m.ColorSpace == codec.ColorSpaceSYCC,
	}
	if m.NumTilesX == 1 && m.NumTilesY == 1 {
		hdr.resolutions = m.NumResolutions
	}
	return hdr, nil
}

// go-jpeg2000 v1.5.12 shares HT block decoder state. Protect reconstruction
// across containers unless the validated main header rules out HT blocks.
var reconstruct sync.Mutex

func (h Header) planes(data []byte) (*codec.FloatImage, error) {
	if !h.standard {
		reconstruct.Lock()
		defer reconstruct.Unlock()
	}
	return codec.DecodeFloat(bytes.NewReader(data))
}

// The integer decoder in go-jpeg2000 v1.5.12 writes the component bytes
// directly into RGBA.Pix, including RGB under zero alpha. Wrap those bytes
// as straight NRGBA without passing through color.RGBA's premultiplication.
func (h Header) decodeInteger(data []byte, reduce int) (image.Image, error) {
	if img := h.lossless(data, reduce); img != nil {
		return img, nil
	}
	if !h.standard {
		reconstruct.Lock()
		defer reconstruct.Unlock()
	}
	img, err := codec.DecodeConfig(bytes.NewReader(data), &codec.Config{ReduceResolution: reduce})
	if err != nil {
		return nil, err
	}
	if img == nil || img.Bounds().Size() != image.Pt(h.Width>>reduce, h.Height>>reduce) {
		return nil, errors.New("invalid JPEG 2000 raster")
	}
	switch v := img.(type) {
	case *image.Gray:
		if h.Components == 1 {
			if h.BitDepth < 8 {
				expandLowDepth(v.Pix, h.BitDepth)
			}
			return v, nil
		}
	case *image.Gray16:
		if h.Components == 1 && h.BitDepth > 8 {
			roundSamples(v.Pix, h.BitDepth)
			return v, nil
		}
	case *image.RGBA64:
		if (h.Components == 3 || h.Components == 4) && h.BitDepth > 8 {
			roundSamples(v.Pix, h.BitDepth)
			if h.associated {
				straighten(v.Pix, 2)
			}
			return &image.NRGBA64{Pix: v.Pix, Stride: v.Stride, Rect: v.Rect}, nil
		}
	case *image.RGBA:
		if h.Components == 3 || h.Components == 4 {
			if h.BitDepth < 8 {
				expandLowDepth(v.Pix, h.BitDepth)
			}
			if h.associated {
				straighten(v.Pix, 1)
			}
			return &image.NRGBA{Pix: v.Pix, Stride: v.Stride, Rect: v.Rect}, nil
		}
	}
	return nil, errors.New("unexpected JPEG 2000 pixel format")
}

// DecodePreview skips high-frequency wavelet bands for small previews of
// single-tile, opaque 8-bit images. Leave at least twice the requested
// resolution on the limiting axis for the final scaler. Halve only exact
// dimensions so fitting the reduced raster preserves the source aspect ratio.
// Check the workspace for each reconstruction separately, including a
// full-resolution retry if the codec cannot reduce this codestream.
func (h Header) DecodePreview(data []byte, box image.Point, check func(int, int, int) error) (image.Image, error) {
	if box.X > 0 && box.Y > 0 && h.BitDepth == 8 && (h.Components == 1 || h.Components == 3) && !h.YCbCr {
		w, height := h.Width, h.Height
		reduce := 0
		for reduce+1 < h.resolutions && w%2 == 0 && height%2 == 0 && (w/4 >= box.X || height/4 >= box.Y) {
			w, height = w/2, height/2
			reduce++
		}
		if reduce > 0 {
			if err := check(w, height, h.Components*16); err != nil {
				return nil, err
			}
			if img, err := h.decodeInteger(data, reduce); err == nil {
				return img, nil
			}
		}
	}
	if err := check(h.Width, h.Height, h.Components*16); err != nil {
		return nil, err
	}
	return h.Decode(data)
}

// Decode reconstructs pixels from the same JPEG 2000 data used by Inspect.
func (h Header) Decode(data []byte) (image.Image, error) {
	// At 16 bits the codec's signed 32-bit scaling product can overflow.
	// Keep that case and color conversions on the full-precision path.
	if (h.BitDepth == 8 || (h.standard && h.BitDepth < 16)) &&
		h.Components != 2 && !h.YCbCr && !(h.associated && h.BitDepth < 8) {
		return h.decodeInteger(data, 0)
	}
	raw, err := h.planes(data)
	if err != nil {
		return nil, err
	}
	// DecodeFloat expands component grids to reference resolution.
	if raw == nil || raw.Bounds().Size() != image.Pt(h.Width, h.Height) || len(raw.Components) != h.Components {
		return nil, errors.New("invalid JPEG 2000 raster")
	}
	for _, p := range raw.Components {
		if len(p) < h.Width*h.Height {
			return nil, errors.New("short JPEG 2000 component")
		}
	}
	return render(raw, h.BitDepth, h.associated, h.YCbCr), nil
}
