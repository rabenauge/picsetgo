// Package macpaint decodes monochrome MacPaint files and MacBinary PNTG data forks.
package macpaint

import (
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/macpaintfile"
	"golang.org/x/text/encoding/charmap"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "macpaint" }
func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "MacPaint monochrome bitmap",
		Extensions:  []string{".mac", ".macp", ".pntg", ".pnt", ".paint"},
		MimeTypes:   []string{"image/x-macpaint"},
	}
}
func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 1, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool        { return d.MatchStructure(b) }
func (Decoder) MatchStructure(b []byte) bool { return macpaintfile.Match(b) }

// Decode reads a MacPaint image and its metadata.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig validates the PackBits stream because MacPaint lacks a signature.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return image.Config{}, err
	}
	return Decoder{}.ImageConfig(data)
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) {
	f, err := macpaintfile.Parse(b)
	if err != nil {
		return image.Config{}, err
	}
	if err = f.Walk(nil); err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: macpaintfile.Width, Height: macpaintfile.Height, ColorModel: color.GrayModel}, nil
}

func (d Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	f, err := macpaintfile.Parse(b)
	if err != nil {
		return nil, err
	}
	const w, h = macpaintfile.Width, macpaintfile.Height
	img := image.NewGray(image.Rect(0, 0, w, h))
	err = f.Walk(func(y int, row []byte) {
		bitplane.DecodeMonoRow(img.Pix[y*w:][:w], row, 255, 0)
	})
	if err != nil {
		return nil, err
	}
	meta := map[string]any{"width": w, "height": h, "bitsPerPixel": 1, "version": f.Version, "compression": "PackBits", "macBinary": f.Offset > 0}
	if f.Patterns != nil {
		meta["patternCount"] = len(f.Patterns) / 8
	}
	if f.Offset > 0 {
		decoder := charmap.Macintosh.NewDecoder()
		meta["filename"], _ = decoder.String(string(b[2 : 2+b[1]]))
		meta["creator"], _ = decoder.String(string(b[69:73]))
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: meta}, nil
}
