// Package jpeg2000 registers decoders and encoders for JP2 containers and
// raw J2K codestreams. Use [github.com/rabenauge/picsetgo/metadata/jpeg2000]
// to edit JP2 metadata or inspect a J2K header without decoding samples.
package jpeg2000

import (
	"bytes"
	"errors"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/jpeg2000"
	codec "github.com/mrjoshuak/go-jpeg2000"
)

type format struct {
	name, description, magic, mime string
	container                      codec.Format
}

var jp2 = format{"jp2", "JPEG 2000 JP2 image", jpeg2000.JP2Signature, "image/jp2", codec.FormatJP2}
var j2k = format{"j2k", "JPEG 2000 codestream", jpeg2000.J2KSignature, "image/j2c", codec.FormatJ2K}

func init() {
	for _, f := range []format{jp2, j2k} {
		picsetgo.Register(f)
		if err := picsetgo.RegisterEncoder(encoder{f}); err != nil {
			panic(err)
		}
	}
}

func (f format) Format() string                  { return f.name }
func (f format) Match(data []byte) bool          { return bytes.HasPrefix(data, []byte(f.magic)) }
func (f format) MatchSignature(data []byte) bool { return f.Match(data) }
func (f format) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: f.name, Description: f.description, Extensions: []string{"." + f.name}, MimeTypes: []string{f.mime}}
}

func (f format) Decode(data []byte) (*picsetgo.Image, error) {
	if !f.Match(data) {
		return nil, errors.New("invalid JPEG 2000 signature")
	}
	h, err := jpeg2000.Inspect(data)
	if err != nil {
		return nil, err
	}
	pixels, err := h.Decode(data)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: pixels, Format: f.name, Meta: map[string]any{"width": h.Width, "height": h.Height, "components": h.Components, "bitDepth": h.BitDepth}}, nil
}
