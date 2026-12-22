// Package ico reads Windows icons containing PNG or DIB images and writes PNG-based icons.
package ico

import (
	"errors"
	"image"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/winicon"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "ico" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: "ico", Description: "Windows icon",
		Extensions: []string{".ico"}, MimeTypes: []string{"image/vnd.microsoft.icon", "image/x-icon"},
	}
}

func (Decoder) Match(data []byte) bool {
	return winicon.Format(data) == "ico"
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not an ICO image")
	}
	return winicon.DecodeLimited(data, limits, 0)
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) { return winicon.DecodeConfig(data) }

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	return winicon.CollectionEntries(data)
}
