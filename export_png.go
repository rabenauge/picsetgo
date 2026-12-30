package picsetgo

import (
	"fmt"
	"image"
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
	src := img.Image
	bpp := 0
	switch v := src.(type) {
	case *image.NRGBA64:
		bpp = 8
		if v.Opaque() {
			bpp = 6
		}
	case *image.RGBA64:
		bpp = 8
		if v.Opaque() {
			src = (*image.NRGBA64)(v)
			bpp = 6
		}
	case *image.NRGBA:
		bpp = 4
		if v.Opaque() {
			bpp = 3
		}
	default:
		encoder := png.Encoder{CompressionLevel: level}
		return encoder.Encode(w, src)
	}
	var stream pngStream
	if err := stream.start(w, src.Bounds().Size(), bpp, level); err != nil {
		return err
	}
	if err := stream.frame(src, src.Bounds()); err != nil {
		return err
	}
	return stream.chunk("IEND", nil, nil)
}
