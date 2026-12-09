package ico

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/iconrender"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// Encoder writes Windows icons with multiple PNG renditions.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: (Decoder{}).FormatInfo(), SupportsTransparency: true,
		SupportsPartialAlpha: true, MaxBitDepth: 8,
	}
}

// Encode writes square renditions at 16, 24, 32, 48, 64, 128 and 256 pixels.
// Each rendition preserves the aspect ratio and centers the image on transparent padding.
func Encode(w io.Writer, img image.Image) error {
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "ico", nil)
}

// ICO PNG payloads require 32-bit RGBA. Keep image/png from dropping the
// alpha channel when all pixels in a rendition are opaque.
type rgbaPNG struct{ *image.NRGBA }

func (rgbaPNG) Opaque() bool { return false }

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: ICO does not use format options", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("ICO requires a writer and image")
	}
	bounds := img.Bounds()
	if err := imagelimit.Dimensions(bounds.Dx(), bounds.Dy()); err != nil {
		return err
	}

	sizes := [...]int{16, 24, 32, 48, 64, 128, 256}
	const headerSize, entrySize = 6, 16
	directory := make([]byte, headerSize+entrySize*len(sizes))
	binary.LittleEndian.PutUint16(directory[2:4], 1)
	binary.LittleEndian.PutUint16(directory[4:6], uint16(len(sizes)))
	var payloads bytes.Buffer
	for i, side := range sizes {
		start := payloads.Len()
		pixels := iconrender.Square(img.Image, bounds, side)
		if err := png.Encode(&payloads, rgbaPNG{pixels}); err != nil {
			return fmt.Errorf("encode %dpx ICO rendition: %w", side, err)
		}
		entry := directory[headerSize+i*entrySize:][:entrySize]
		entry[0], entry[1] = byte(side), byte(side) // Zero denotes 256 pixels.
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		binary.LittleEndian.PutUint32(entry[8:12], uint32(payloads.Len()-start))
		binary.LittleEndian.PutUint32(entry[12:16], uint32(len(directory)+start))
	}
	if err := nativeexport.Write(w, directory); err != nil {
		return err
	}
	return nativeexport.Write(w, payloads.Bytes())
}
