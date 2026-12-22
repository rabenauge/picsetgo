// Package openexr reads and writes single-part OpenEXR images in pure Go.
// The decoder reads scanline or tiled data and preserves HDR samples in
// selected HALF/FLOAT RGB(A) or Y(A) channels. Decoding uses memory buffers
// only, including on WebAssembly. The registered encoder writes
// FLOAT scanlines with lossless ZIP compression.
//
// Use [github.com/rabenauge/picsetgo/metadata/openexr] to inspect headers or
// edit comments and owner attributes on a selected part.
package openexr

import (
	"bytes"
	"image"

	"github.com/rabenauge/picsetgo"
)

type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "openexr" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 32, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "openexr", Description: "OpenEXR HDR image (pure Go)", Extensions: []string{".exr"}, MimeTypes: []string{"image/x-exr"}}
}
func (Decoder) Match(data []byte) bool {
	return len(data) >= 4 && bytes.Equal(data[:4], []byte{0x76, 0x2f, 0x31, 1})
}
func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
