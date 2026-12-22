// Package cur decodes Windows cursor files containing PNG or DIB images.
package cur

import (
	"bytes"
	"errors"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/winicon"
)

// Decoder reads the largest readable cursor and its hotspot.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "cur" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "cur", Description: "Windows cursor", Extensions: []string{".cur"}, MimeTypes: []string{"image/x-win-bitmap"}}
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool { return winicon.MatchCursor(data) }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if winicon.Format(data) != "cur" {
		return nil, errors.New("not a CUR image")
	}
	return winicon.DecodeLimited(data, limits, 0)
}

// Decode reads a Windows cursor and returns a *picsetgo.Image with the
// selected rendition's hotspot in the hotspotX and hotspotY metadata.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

// DecodeConfig buffers the file and reports the preferred rendition's image
// header. Decode can fall back to a smaller rendition if pixels are damaged.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return image.Config{}, err
	}
	if winicon.Format(data) != "cur" {
		return image.Config{}, errors.New("not a CUR image")
	}
	return winicon.DecodeConfig(data)
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	return winicon.CollectionEntries(data)
}
