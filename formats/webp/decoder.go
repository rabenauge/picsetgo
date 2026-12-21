// Package webp registers a decoder and a lossless or lossy encoder for static WebP images.
// For global EXIF and XMP edits in still or animated files, see
// [github.com/rabenauge/picsetgo/metadata/webp].
package webp

import (
	"bytes"
	"errors"
	"image"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	stdwebp "golang.org/x/image/webp"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "webp" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "webp",
		Description: "WebP static image",
		Extensions:  []string{".webp"},
		MimeTypes:   []string{"image/webp"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a WebP image")
	}
	config, err := stdwebp.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if err := imagelimit.Dimensions(config.Width, config.Height); err != nil {
		return nil, err
	}
	img, err := stdwebp.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta: map[string]any{
			"width":  config.Width,
			"height": config.Height,
		},
	}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return stdwebp.DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }
