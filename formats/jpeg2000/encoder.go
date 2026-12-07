package jpeg2000

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	codec "github.com/mrjoshuak/go-jpeg2000"
)

type encoder struct{ format }

func (e encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{FormatInfo: e.format.FormatInfo(), SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16}
}

func (e encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: JPEG 2000 uses lossless encoding", picsetgo.ErrInvalidEncodeOptions)
	}
	b := img.Bounds()
	if err := imagelimit.Dimensions(b.Dx(), b.Dy()); err != nil {
		return err
	}
	// Use the same component budget on export and import so our output can
	// be reopened under the decoder's allocation limits.
	components := 4
	switch img.Image.(type) {
	case *image.Gray, *image.Gray16:
		components = 1
	}
	if _, err := imagelimit.Bytes(b.Dx(), b.Dy(), components, 16); err != nil {
		return err
	}
	src := img.Image
	switch src.(type) {
	case *image.Gray, *image.Gray16, *image.NRGBA, *image.NRGBA64:
	default:
		var dst draw.Image
		switch src.(type) {
		case *image.RGBA, *image.YCbCr, *image.NYCbCrA, *image.CMYK:
			dst = image.NewNRGBA(b)
		default:
			dst = image.NewNRGBA64(b)
		}
		draw.Draw(dst, b, src, b.Min, draw.Src)
		src = dst
	}
	opts := codec.DefaultOptions()
	opts.Format = e.container
	opts.Lossless = true
	opts.NumResolutions = min(opts.NumResolutions, bits.Len(uint(min(b.Dx(), b.Dy()))))
	var buf bytes.Buffer
	if err := codec.Encode(&buf, src, opts); err != nil {
		return err
	}
	if components == 4 && e.container == codec.FormatJP2 {
		return writeJP2Alpha(w, buf.Bytes())
	}
	_, err := buf.WriteTo(w)
	return err
}
