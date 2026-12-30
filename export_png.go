package picsetgo

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
)

// PNGOptions configures PNG compression. The zero value uses png.DefaultCompression.
type PNGOptions struct {
	CompressionLevel png.CompressionLevel
}

type pngEncoder struct{}

func (pngEncoder) FormatInfo() ExportFormatInfo {
	return ExportFormatInfo{
		FormatInfo:           FormatInfo{Format: "png", Description: "Portable Network Graphics", Extensions: []string{".png"}, MimeTypes: []string{"image/png"}},
		SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16,
	}
}

func pngCompression(options any) (png.CompressionLevel, error) {
	var level png.CompressionLevel
	if options != nil {
		opts, ok := options.(*PNGOptions)
		if !ok {
			return 0, fmt.Errorf("%w: PNG expects *PNGOptions", ErrInvalidEncodeOptions)
		}
		if opts != nil {
			level = opts.CompressionLevel
		}
	}
	switch level {
	case png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression:
	default:
		return 0, fmt.Errorf("%w: unsupported PNG compression level %d", ErrInvalidEncodeOptions, level)
	}
	return level, nil
}

func (pngEncoder) Encode(w io.Writer, img *Image, options any) error {
	level, err := pngCompression(options)
	if err != nil {
		return err
	}
	encoder := png.Encoder{CompressionLevel: level}
	src := img.Image
	// Opaque RGBA64 and NRGBA64 have the same big-endian channel layout.
	switch p := src.(type) {
	case *image.NRGBA64:
		if p.Opaque() {
			src = opaquePNG16{(*image.RGBA64)(p)}
		} else {
			return encodePNG16Alpha(w, p, level)
		}
	case *image.RGBA64:
		if p.Opaque() {
			src = opaquePNG16{p}
		} else {
			return encodePNG16Alpha(w, p, level)
		}
	}
	return encoder.Encode(w, src)
}

type opaquePNG16 struct{ *image.RGBA64 }

func (opaquePNG16) Opaque() bool { return true }

// image/png reads opaque 16-bit samples via At(...).RGBA(). Returning
// a pointer into the source avoids boxing a color value per sample.
func (p opaquePNG16) At(x, y int) color.Color {
	i := p.PixOffset(x, y)
	return (*pngRGB16)(p.Pix[i : i+6])
}

type pngRGB16 [6]byte

func (p *pngRGB16) RGBA() (r, g, b, a uint32) {
	be := binary.BigEndian
	return uint32(be.Uint16(p[:2])), uint32(be.Uint16(p[2:4])), uint32(be.Uint16(p[4:])), 0xffff
}

func encodePNG16Alpha(w io.Writer, src image.Image, level png.CompressionLevel) error {
	var stream pngStream
	if err := stream.start(w, src.Bounds().Size(), 8, level); err != nil {
		return err
	}
	if err := stream.frame(src, src.Bounds()); err != nil {
		return err
	}
	return pngChunk(w, "IEND", nil)
}
