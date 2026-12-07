// Package tim2 decodes standard PlayStation 2 TIM2 revision 4 images.
package tim2

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "tim2" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "tim2",
		Description: "PlayStation 2 TIM2 image (first picture, base mipmap level)",
		Extensions:  []string{".tm2", ".tim2"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 4 && string(data[:4]) == "TIM2"
}

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

// readColor uses the reference TIM2 RGB16 expansion (zero-filled low bits),
// and maps the PS2's full-opacity alpha 0x80 to ordinary eight-bit alpha.
func readColor(data []byte, kind byte) color.NRGBA {
	switch kind {
	case 1:
		v := binary.LittleEndian.Uint16(data)
		alpha := uint8(0)
		if v&0x8000 != 0 {
			alpha = 255
		}
		return color.NRGBA{R: uint8(v&31) << 3, G: uint8(v>>5&31) << 3, B: uint8(v>>10&31) << 3, A: alpha}
	case 2:
		return color.NRGBA{R: data[0], G: data[1], B: data[2], A: 255}
	default: // RGB32; callers validate the color type before reading.
		alpha := min(int(data[3])*2, 255)
		return color.NRGBA{R: data[0], G: data[1], B: data[2], A: uint8(alpha)}
	}
}

func (p pictureHeader) palette() ([]color.NRGBA, int, error) {
	if p.imageType < 4 {
		if p.clutType != 0 || p.colors != 0 || p.clutSize != 0 {
			return nil, 0, errors.New("direct-color TIM2 picture must not contain a CLUT")
		}
		return nil, 0, nil
	}
	kind := p.clutType & 63
	if kind < 1 || kind > 3 {
		return nil, 0, fmt.Errorf("unsupported TIM2 CLUT type %d", p.clutType)
	}
	paletteSize := 16
	if p.imageType == 5 {
		paletteSize = 256
	}
	compoundFlag := p.clutType&0x40 != 0
	csm2 := p.clutType&0x80 != 0
	if compoundFlag && (csm2 || p.imageType != 4) {
		return nil, 0, errors.New("invalid TIM2 compound CLUT storage mode")
	}
	if p.colors == 0 || p.colors%paletteSize != 0 || (compoundFlag && p.colors%32 != 0) {
		return nil, 0, errors.New("TIM2 CLUT must contain complete palettes")
	}
	colorBytes := int(kind) + 1
	if p.colors*colorBytes > p.clutSize {
		return nil, 0, errors.New("truncated TIM2 CLUT data")
	}
	clut := p.data[p.headerSize+p.imageSize:]
	palette := make([]color.NRGBA, paletteSize)
	compound := compoundFlag || (!csm2 && p.imageType == 5)
	for i := range palette {
		stored := i
		if compound {
			// Exchange index bits 3 and 4 within each group of 32 entries.
			stored = i&^24 | (i&8)<<1 | (i&16)>>1
		}
		palette[i] = readColor(clut[stored*colorBytes:], kind)
	}
	return palette, p.colors / paletteSize, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a TIM2 image")
	}
	if len(data) < 16 {
		return nil, errors.New("truncated TIM2 file header")
	}
	if data[4] != 4 {
		return nil, fmt.Errorf("unsupported TIM2 format version %d", data[4])
	}
	alignment := 16
	switch data[5] {
	case 0:
	case 1:
		alignment = 128
	default:
		return nil, fmt.Errorf("unsupported TIM2 alignment format %d", data[5])
	}
	count := int(binary.LittleEndian.Uint16(data[6:8]))
	if count == 0 {
		return nil, errors.New("invalid TIM2 picture count 0")
	}
	if len(data) < alignment {
		return nil, errors.New("truncated TIM2 aligned file header")
	}
	// Validate the framing of every declared picture before rendering the first.
	offset := alignment
	var first pictureHeader
	for i := 0; i < count; i++ {
		p, n, err := readPicture(data[offset:], alignment)
		if err != nil {
			return nil, fmt.Errorf("TIM2 picture %d: %w", i, err)
		}
		if i == 0 {
			first = p
		}
		offset += n
	}
	if err := first.validateImage(); err != nil {
		return nil, err
	}
	if _, err := imagelimit.Bytes(first.width, first.height, 4); err != nil {
		return nil, err
	}
	palette, paletteCount, err := first.palette()
	if err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, first.width, first.height))
	pixels := first.data[first.headerSize : first.headerSize+first.imageSize]
	for y := 0; y < first.height; y++ {
		for x := 0; x < first.width; x++ {
			i := y*first.width + x
			var c color.NRGBA
			switch first.imageType {
			case 4:
				index := pixels[i/2] >> uint(4*(i%2)) & 15
				c = palette[index]
			case 5:
				c = palette[pixels[i]]
			default:
				c = readColor(pixels[i*(int(first.imageType)+1):], first.imageType)
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var warnings []string
	if count > 1 {
		warnings = append(warnings, fmt.Sprintf("TIM2 contains %d pictures; using the first picture", count))
	}
	if first.mipmaps > 1 {
		warnings = append(warnings, fmt.Sprintf("TIM2 contains %d mipmap levels; using the base level", first.mipmaps))
	}
	if paletteCount > 1 {
		warnings = append(warnings, fmt.Sprintf("TIM2 contains %d palettes; using the first palette", paletteCount))
	}
	if offset < len(data) {
		warnings = append(warnings, fmt.Sprintf("TIM2 trailing data ignored (%d bytes)", len(data)-offset))
	}
	for _, v := range data[8:16] {
		if v != 0 {
			warnings = append(warnings, "TIM2 reserved file header bytes are nonzero; ignored")
			break
		}
	}
	bitDepth := [...]int{0, 16, 24, 32, 4, 8}[first.imageType]
	meta := map[string]any{
		"width": first.width, "height": first.height, "bitDepth": bitDepth,
		"version": int(data[4]), "alignment": alignment,
		"pictureCount": count, "selectedPicture": 0, "mipmapCount": int(first.mipmaps),
		"paletteCount": paletteCount, "clutType": int(first.clutType),
		"gsTex0": first.tex0, "gsTex1": first.tex1, "gsRegs": first.regs, "gsTexClut": first.texClut,
	}
	if paletteCount > 0 {
		meta["selectedPalette"] = 0
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: meta, Warnings: warnings}, nil
}
