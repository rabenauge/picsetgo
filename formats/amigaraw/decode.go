// Package amigaraw decodes explicitly described headerless Amiga bitplanes.
// Headerless files have no reliable signature, so this codec is not registered
// for automatic detection. Options and encoded bytes are borrowed for the call.
package amigaraw

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math/bits"
	"slices"

	"github.com/rabenauge/picsetgo/internal/bitplane"
)

// Options describes the external information missing from a raw bitmap.
// Planes0 derives the depth from Palette (EHB always6). Empty Layout is
// row-interleaved; empty VideoStandard assumes PAL. Mask adds a final mask plane.
// Palette alpha is retained unless Mask explicitly replaces it with 0/255.
type Options struct {
	Width, Height int
	ModeID        string
	Palette       []color.NRGBA
	Planes        int
	Layout        string
	Mask          bool
	VideoStandard string
	Interlaced    bool
}

// Header is validated before decoder allocation. AspectX/Y retain the original
// display ratio's numerator/denominator. ConsumedBytes excludes retained trailing
// input. PayloadBytes conservatively covers the returned arrays and palette.
type Header struct {
	Width, Height, Planes         int
	ModeID, Layout, VideoStandard string
	Mask, Interlaced              bool
	AspectX, AspectY              int
	ConsumedBytes                 int
	PayloadBytes                  int64
}
type Decoded struct {
	Header        Header
	Pixels        *image.NRGBA
	Indices, Mask []byte
	Palette       []color.NRGBA
	Warnings      []string
}

// Inspect validates the complete input geometry/options without allocating pixel
// arrays. Explicit unsupported values are errors rather than guessed fallbacks.
func Inspect(length int, o Options) (Header, error) {
	h := Header{Width: o.Width, Height: o.Height, ModeID: o.ModeID, Planes: o.Planes, Layout: o.Layout, Mask: o.Mask, VideoStandard: o.VideoStandard, Interlaced: o.Interlaced}
	if length < 0 || length > 64<<20 || o.Width < 1 || o.Height < 1 || o.Width > 16384 || o.Height > 16384 || int64(o.Width)*int64(o.Height) > 16<<20 {
		return Header{}, errors.New("amiga raw: invalid or oversized geometry/input")
	}
	if len(o.Palette) < 1 || len(o.Palette) > 256 {
		return Header{}, errors.New("amiga raw: palette requires 1..256 entries")
	}
	switch o.ModeID {
	case "ocs-indexed", "ocs-ehb", "aga-indexed":
		h.AspectX = 44
	case "ocs-hires-indexed", "aga-hires-indexed":
		h.AspectX = 22
	case "ecs-superhires-indexed", "aga-superhires-indexed":
		h.AspectX = 11
	case "ocs-ham6", "aga-ham8":
		return Header{}, errors.New("amiga raw: HAM is not supported by the editor")
	default:
		return Header{}, fmt.Errorf("amiga raw: unknown mode %q", o.ModeID)
	}
	if h.Planes == 0 {
		h.Planes = bits.Len(uint(max(2, len(o.Palette)) - 1))
		if o.ModeID == "ocs-ehb" {
			h.Planes = 6
		}
	}
	if h.Planes < 1 || h.Planes > 8 {
		return Header{}, errors.New("amiga raw: planes must be 1..8")
	}
	if h.Layout == "" {
		h.Layout = "row-interleaved"
	}
	if h.Layout != "row-interleaved" && h.Layout != "plane-major" {
		return Header{}, errors.New("amiga raw: invalid planar layout")
	}
	if h.VideoStandard == "" {
		h.VideoStandard = "pal"
	}
	switch h.VideoStandard {
	case "pal":
		h.AspectY = 44
	case "ntsc":
		h.AspectY = 52
	default:
		return Header{}, errors.New("amiga raw: invalid video standard")
	}
	if h.Interlaced {
		h.AspectY /= 2
	}
	stored := h.Planes
	if h.Mask {
		stored++
	}
	h.ConsumedBytes = ((h.Width + 15) / 16) * 2 * stored * h.Height
	if length < h.ConsumedBytes {
		return Header{}, errors.New("amiga raw: data shorter than the described plane rows")
	}
	h.PayloadBytes = int64(h.Width)*int64(h.Height)*5 + 4096
	if h.Mask {
		h.PayloadBytes += int64(h.Width) * int64(h.Height)
	}
	return h, nil
}

// DecodeContext owns its returned arrays, borrows input synchronously, and checks
// cancellation per row. Indices outside the supplied palette render opaque black,
// matching the reference decoder; the original indices are still preserved.
func DecodeContext(ctx context.Context, data []byte, o Options) (*Decoded, error) {
	if ctx == nil {
		return nil, errors.New("amiga raw: nil context")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	h, e := Inspect(len(data), o)
	if e != nil {
		return nil, e
	}
	palette := slices.Clone(o.Palette)
	if o.ModeID == "ocs-ehb" {
		palette = palette[:min(32, len(palette))]
		base := len(palette)
		for i := 0; i < base; i++ {
			c := palette[i]
			palette = append(palette, color.NRGBA{R: c.R >> 1, G: c.G >> 1, B: c.B >> 1, A: 255})
		}
	}
	d := &Decoded{Header: h, Pixels: image.NewNRGBA(image.Rect(0, 0, h.Width, h.Height)), Indices: make([]byte, h.Width*h.Height), Palette: palette}
	if h.Mask {
		d.Mask = make([]byte, h.Width*h.Height)
	}
	if o.VideoStandard == "" {
		d.Warnings = append(d.Warnings, "ASSUMED_DISPLAY_PROFILE: Assumed PAL for raw Amiga data")
	}
	if len(data) > h.ConsumedBytes {
		d.Warnings = append(d.Warnings, "TRAILING_DATA: Bytes after described planar bitmap retained")
	}
	rowBytes := (h.Width + 15) / 16 * 2
	stored := h.Planes
	if h.Mask {
		stored++
	}
	rowStride, planeStride := rowBytes*stored, rowBytes
	if h.Layout == "plane-major" {
		rowStride, planeStride = rowBytes, rowBytes*h.Height
	}
	var rgba [256]uint32
	for i, c := range palette {
		rgba[i] = uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
	}
	for i := len(palette); i < 1<<h.Planes; i++ {
		rgba[i] = 0xff000000
	}
	for y := range h.Height {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		src := data[y*rowStride:]
		indices := d.Indices[y*h.Width:][:h.Width]
		bitplane.DecodeRow(indices, src, planeStride, h.Planes)
		pixels := d.Pixels.Pix[y*d.Pixels.Stride:][:d.Pixels.Stride]
		for x, index := range indices {
			binary.LittleEndian.PutUint32(pixels[x*4:], rgba[index])
		}
		if h.Mask {
			mask := d.Mask[y*h.Width:][:h.Width]
			bitplane.DecodeMonoRow(mask, src[h.Planes*planeStride:], 0, 1)
			for x, opaque := range mask {
				pixels[x*4+3] = 255 * opaque
			}
		}
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return d, nil
}
