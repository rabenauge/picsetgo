// Package pkm decodes PKM 1.0 and 2.0 textures.
package pkm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "pkm" }
func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "pkm", Description: "PKM 1.0/2.0 ETC and EAC textures", Extensions: []string{".pkm"}}
}
func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }
func (Decoder) MatchSignature(b []byte) bool {
	return len(b) >= 6 && (string(b[:6]) == "PKM 10" || string(b[:6]) == "PKM 20")
}

var pkmFormats = [...]texturemobile.Format{
	0: texturemobile.ETC1, 1: texturemobile.ETC2RGB, // Type 2 is reserved.
	3: texturemobile.ETC2RGBA, 4: texturemobile.ETC2A1, 5: texturemobile.EACR, 6: texturemobile.EACRG,
	7: texturemobile.EACRSigned, 8: texturemobile.EACRGSigned,
	9: texturemobile.ETC2RGB, 10: texturemobile.ETC2RGBA, 11: texturemobile.ETC2A1,
}

type header struct {
	w, h int
	f    texturemobile.Format
	srgb bool
}

func parse(b []byte) (header, error) {
	if len(b) < 16 {
		return header{}, io.ErrUnexpectedEOF
	}
	if !(Decoder{}).MatchSignature(b) {
		return header{}, errors.New("invalid PKM identifier")
	}
	id := binary.BigEndian.Uint16(b[6:])
	if int(id) >= len(pkmFormats) || pkmFormats[id] == 0 || (b[4] == '1' && id != 0) {
		return header{}, fmt.Errorf("unsupported PKM format %d for %s", id, b[:6])
	}
	word := func(n int) int { return int(binary.BigEndian.Uint16(b[n:])) }
	w, h := word(12), word(14)
	if err := imagelimit.Dimensions(w, h); err != nil {
		return header{}, err
	}
	if word(8) != (w+3)&^3 || word(10) != (h+3)&^3 {
		return header{}, errors.New("invalid PKM padded dimensions")
	}
	return header{w, h, pkmFormats[id], id >= 9}, nil
}

func (Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	h, err := parse(b)
	if err != nil {
		return nil, err
	}
	img, err := h.f.Decode(b[16:], h.w, h.h, h.srgb)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: "pkm", Meta: map[string]any{
		"width": h.w, "height": h.h, "version": string(b[4:5]) + ".0",
		"pixelFormat": h.f.String(), "sRGB": h.srgb,
	}}, nil
}

func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, 16)
	if err != nil {
		return image.Config{}, err
	}
	h, err := parse(b)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.w, Height: h.h, ColorModel: color.NRGBAModel}, nil
}
