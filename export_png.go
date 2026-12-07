package picsetgo

import (
	"fmt"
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

func (pngEncoder) Encode(w io.Writer, img *Image, options any) error {
	var encoder png.Encoder
	if options != nil {
		opts, ok := options.(*PNGOptions)
		if !ok {
			return fmt.Errorf("%w: PNG expects *PNGOptions", ErrInvalidEncodeOptions)
		}
		if opts != nil {
			encoder.CompressionLevel = opts.CompressionLevel
		}
	}
	switch encoder.CompressionLevel {
	case png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression:
	default:
		return fmt.Errorf("%w: unsupported PNG compression level %d", ErrInvalidEncodeOptions, encoder.CompressionLevel)
	}
	return encoder.Encode(w, img.Image)
}
