// Package jpeg imports and exports JPEG images using Go's standard library.
// For EXIF, XMP, IPTC and comment edits that preserve JPEG scans, see
// [github.com/rabenauge/picsetgo/metadata/jpeg].
package jpeg

import (
	"bytes"
	"image"
	stdjpeg "image/jpeg"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/previewcodec/jpegcodec"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "jpeg" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "jpeg", Description: "JPEG photograph",
		Extensions: []string{".jpg", ".jpeg"}, MimeTypes: []string{"image/jpeg"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\xff\xd8\xff"))
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	r := bytes.NewReader(data)
	cfg, err := DecodeConfig(r)
	if err != nil {
		return nil, err
	}
	r.Reset(data)
	pixels, err := stdjpeg.Decode(r)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: pixels, Format: d.Format(), Meta: map[string]any{
		"width": cfg.Width, "height": cfg.Height,
	}}, nil
}

// Decode reads a JPEG image in its native pixel representation.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads the dimensions and color model before allocating pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	cfg, err := jpegcodec.JPEGConfig(r)
	if err != nil {
		return image.Config{}, err
	}
	return cfg, nil
}
