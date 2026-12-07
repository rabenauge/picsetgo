// Package openexr imports single-part scanline and tiled OpenEXR images in pure
// Go. The selected HALF/FLOAT RGB(A) or Y(A) channels retain their HDR samples.
// Decoding uses memory buffers only, including on WebAssembly.
package openexr

import (
	"bytes"

	"github.com/rabenauge/picsetgo"
)

type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "openexr" }
func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "openexr", Description: "OpenEXR HDR image (pure Go)", Extensions: []string{".exr"}, MimeTypes: []string{"image/x-exr"}}
}
func (Decoder) Match(data []byte) bool {
	return len(data) >= 4 && bytes.Equal(data[:4], []byte{0x76, 0x2f, 0x31, 1})
}
func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }
