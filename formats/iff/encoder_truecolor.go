package iff

import (
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"math"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

type trueColorSource struct {
	head bmhd
	camg []byte
}

func (*trueColorSource) SystemName() string     { return "Amiga" }
func (*trueColorSource) Fields() map[string]any { return nil }

// An ILBM-24 stores the eight bitplanes of each RGB channel least significant
// first. The optional opacity plane follows blue in each scanline.
func encodeTrueColor24(w io.Writer, src image.Image, opts picsetgo.ILBMEncodeOptions, metadata bitmapExportMetadata, source *trueColorSource) error {
	if opts.Hardware != "" || opts.VideoStandard != "" || opts.Interlaced || opts.ModeID != "" || opts.Palette != nil {
		return nativeexport.InvalidOptions("24-plane ILBM uses direct RGB and accepts no indexed display profile or palette")
	}
	if opts.Compression != "" && opts.Compression != "none" && opts.Compression != "byterun1" {
		return nativeexport.InvalidOptions("ILBM compression must be none or byterun1")
	}
	b := src.Bounds()
	width, height := b.Dx(), b.Dy()
	if b.Empty() || width > math.MaxUint16 || height > math.MaxUint16 || imagelimit.Dimensions(width, height) != nil {
		return nativeexport.Invalid("dimensions", "image exceeds ILBM bitmap dimensions or pixel limit", -1, -1, 0, 0)
	}
	rowBytes := 2 * ((width + 15) / 16)
	// Keep room for the mask until the last source pixel has been checked.
	// The encoder only needs its own planar data after this pass.
	stride := 25 * rowBytes
	size, err := imagelimit.Bytes(stride, height)
	if err != nil {
		return nativeexport.Invalid("dimensions", "24-plane ILBM raster exceeds the byte limit", -1, -1, 0, 0)
	}
	raster := make([]byte, size)
	hasMask := source != nil && source.head.Masking == maskHasMask
	paletted, _ := src.(*image.Paletted)
	for y := range height {
		row := raster[y*stride : (y+1)*stride]
		for x := range width {
			px, py := b.Min.X+x, b.Min.Y+y
			if paletted != nil && int(paletted.ColorIndexAt(px, py)) >= len(paletted.Palette) {
				return nativeexport.Invalid("palette-index", "pixel references a missing palette entry", x, y, 1, 1)
			}
			c, exact := trueColor8(src.At(px, py))
			if !exact {
				return nativeexport.Invalid("color-precision", "24-plane ILBM requires exact 8-bit RGB and binary alpha", x, y, 1, 1)
			}
			column := x / 8
			mask := byte(0x80 >> (x % 8))
			if c.A == 0 {
				hasMask = true
			} else {
				row[24*rowBytes+column] |= mask
			}
			for channel, value := range [3]byte{c.R, c.G, c.B} {
				for bit := 0; value != 0; bit++ {
					if value&1 != 0 {
						row[(8*channel+bit)*rowBytes+column] |= mask
					}
					value >>= 1
				}
			}
		}
	}

	h := bmhd{NPlanes: 24, XAspect: 1, YAspect: 1}
	var camg []byte
	if source != nil {
		h = source.head
		camg = source.camg
	} else {
		// BMHD's bitmap dimensions are unsigned, its page dimensions signed.
		if width <= math.MaxInt16 {
			h.PageW = int16(width)
		}
		if height <= math.MaxInt16 {
			h.PageH = int16(height)
		}
	}
	h.W, h.H = uint16(width), uint16(height)
	h.XAspect, h.YAspect = metadata.aspect(h.XAspect, h.YAspect)
	planes := 24
	if hasMask {
		h.Masking = maskHasMask
		planes++
	}
	compressed := opts.Compression == "byterun1"
	h.Compression = 0
	if compressed {
		h.Compression = 1
	}
	header, err := binary.Append(nil, binary.BigEndian, h)
	if err != nil {
		return err
	}
	return writeBitmap(w, header, nil, camg, func(visit func([]byte) error) error {
		var packed []byte
		for y := range height {
			row := raster[y*stride : y*stride+planes*rowBytes]
			if !compressed {
				if err := visit(row); err != nil {
					return err
				}
				continue
			}
			for len(row) > 0 {
				packed = appendByteRunRow(packed[:0], row[:rowBytes])
				if err := visit(packed); err != nil {
					return err
				}
				row = row[rowBytes:]
			}
		}
		return nil
	}, metadata.chunks...)
}

// Preserve straight RGB beneath a transparent mask, including NRGBA64 when
// each component is exactly representable in eight bits.
func trueColor8(c color.Color) (color.NRGBA, bool) {
	switch p := c.(type) {
	case color.NRGBA:
		return p, p.A == 0 || p.A == 255
	case color.NRGBA64:
		return color.NRGBA{R: byte(p.R >> 8), G: byte(p.G >> 8), B: byte(p.B >> 8), A: byte(p.A >> 8)},
			(p.A == 0 || p.A == 65535) && p.R%257 == 0 && p.G%257 == 0 && p.B%257 == 0
	case *color.NRGBA:
		if p != nil {
			return trueColor8(*p)
		}
	case *color.NRGBA64:
		if p != nil {
			return trueColor8(*p)
		}
	}
	return nativeexport.Color8(c)
}
