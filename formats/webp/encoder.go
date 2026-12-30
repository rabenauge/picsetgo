package webp

import (
	"errors"
	"fmt"
	"io"

	webpenc "github.com/mayahiro/go-webp"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// EncodeOptions selects the compression used for each WebP frame.
type EncodeOptions struct {
	// Quality 0 preserves all 8-bit RGBA samples using VP8L. Values from
	// 1 to 100 select lossy VP8 color encoding with lossless alpha.
	Quality int
	// LowMemory uses a streaming lossless search when Quality is zero.
	// It reduces working memory and can produce larger files.
	LowMemory bool
	// Fast uses a faster lossless search that may produce larger files.
	Fast bool
}

// Encoder writes still and animated WebP images.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo:        (Decoder{}).FormatInfo(),
		SupportsAnimation: true, SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 8,
	}
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	var settings webpenc.Options
	if options != nil {
		opts, ok := options.(*EncodeOptions)
		if !ok || (opts != nil && (opts.Quality < 0 || opts.Quality > 100)) {
			return fmt.Errorf("%w: expected *webp.EncodeOptions with quality from 0 to 100", picsetgo.ErrInvalidEncodeOptions)
		}
		if opts != nil && opts.Fast {
			if opts.Quality != 0 || opts.LowMemory {
				return fmt.Errorf("%w: WebP Fast requires lossless quality 0 without LowMemory", picsetgo.ErrInvalidEncodeOptions)
			}
			settings.Mode = webpenc.ModeFast
		} else if opts != nil && opts.LowMemory {
			if opts.Quality != 0 {
				return fmt.Errorf("%w: WebP LowMemory requires lossless quality 0", picsetgo.ErrInvalidEncodeOptions)
			}
			settings.Mode = webpenc.ModeLowMemory
		} else if opts != nil && opts.Quality > 0 {
			settings.Compression = webpenc.CompressionLossy
			settings.Quality = opts.Quality
		}
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("WebP requires a writer and image")
	}
	size := img.Bounds().Size()
	if err := imagelimit.Dimensions(size.X, size.Y); err != nil {
		return err
	}
	if len(img.Frames) > 0 {
		return encodeAnimation(w, img, &settings)
	}
	return webpenc.Encode(w, img.Image, &settings)
}
