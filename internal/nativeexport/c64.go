package nativeexport

import (
	"fmt"
	"image"
	"image/color"
	"sync"

	"github.com/rabenauge/picsetgo"
)

// C64Scratch belongs to one encoder until its synchronous write finishes.
// Each successful conversion overwrites its entire code raster.
type C64Scratch struct {
	codes  [320 * 200]byte
	Output [10003]byte // largest supported native file is Koala
	lookup map[color.NRGBA]byte
}

var c64Pool = sync.Pool{New: func() any {
	return &C64Scratch{lookup: make(map[color.NRGBA]byte, 16)}
}}

func BorrowC64Scratch() *C64Scratch {
	s := c64Pool.Get().(*C64Scratch)
	clear(s.Output[:]) // includes format padding, headers and partially filled bytes
	clear(s.lookup)
	return s
}

func (s *C64Scratch) Release() { c64Pool.Put(s) }

// C64Codes preserves the indices of images produced by the native C64
// decoders. Other images must match the chosen display palette exactly.
// Callers validate their fixed raster dimensions before borrowing scratch.
func (s *C64Scratch) C64Codes(img *picsetgo.Image, options picsetgo.C64EncodeOptions, defaults color.Palette) ([]byte, error) {
	palette := defaults
	if options.DisplayPalette != nil {
		palette = options.DisplayPalette
	}
	if len(palette) != 16 {
		return nil, fmt.Errorf("%w: %w", picsetgo.ErrInvalidEncodeOptions, Invalid("c64-palette", "display palette must contain 16 opaque, distinct colors", -1, -1, 0, 0))
	}
	lookup := s.lookup
	for i, c := range palette {
		rgb, ok := Color8(c)
		if _, duplicate := lookup[rgb]; !ok || rgb.A != 255 || duplicate {
			return nil, fmt.Errorf("%w: %w", picsetgo.ErrInvalidEncodeOptions, Invalid("c64-palette", "display palette must contain 16 opaque, distinct 8-bit colors", -1, -1, 0, 0))
		}
		lookup[rgb] = byte(i)
	}
	paletted, native := img.Image.(*image.Paletted)
	native = native && (img.Format == "koala" || img.Format == "artstudio" || img.Format == "doodle")
	if native && len(paletted.Palette) != 16 {
		return nil, Invalid("c64-palette", "native C64 input needs 16 palette entries", -1, -1, 0, 0)
	}
	bounds := img.Bounds()
	codes := s.codes[:bounds.Dx()*bounds.Dy()]
	var validated [16]bool
	for y := 0; y < bounds.Dy(); y++ {
		for x := 0; x < bounds.Dx(); x++ {
			px, py := bounds.Min.X+x, bounds.Min.Y+y
			if paletted != nil && int(paletted.ColorIndexAt(px, py)) >= len(paletted.Palette) {
				return nil, Invalid("palette-index", "pixel references a missing palette entry", x, y, 1, 1)
			}
			var code byte
			if native {
				code = paletted.ColorIndexAt(px, py)
				if code > 15 {
					return nil, Invalid("c64-code", "native color code exceeds 15", x, y, 1, 1)
				}
				if !validated[code] {
					c, ok := Color8(paletted.Palette[code])
					if !ok || c.A != 255 {
						return nil, Invalid("c64-alpha", "C64 output requires opaque pixels", x, y, 1, 1)
					}
					validated[code] = true
				}
			} else {
				rgb, exact := Color8(img.At(px, py))
				var exists bool
				code, exists = lookup[rgb]
				if !exact || rgb.A != 255 || !exists {
					return nil, Invalid("c64-color", "pixel must exactly match an opaque C64 display color", x, y, 1, 1)
				}
			}
			codes[y*bounds.Dx()+x] = code
		}
	}
	return codes, nil
}

func C64CellMasks(codes []byte, width, cellWidth int) [1000]uint16 {
	var masks [1000]uint16
	for y := 0; y < 200; y++ {
		for x := 0; x < width; x++ {
			masks[(y/8)*40+x/cellWidth] |= 1 << codes[y*width+x]
		}
	}
	return masks
}

// C64Options validates the encoder-specific value before any image work.
func C64Options(value any) (picsetgo.C64EncodeOptions, error) {
	if value == nil {
		return picsetgo.C64EncodeOptions{}, nil
	}
	options, ok := value.(*picsetgo.C64EncodeOptions)
	if !ok {
		return picsetgo.C64EncodeOptions{}, fmt.Errorf("%w: C64 expects *C64EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
	}
	if options == nil {
		return picsetgo.C64EncodeOptions{}, nil
	}
	return *options, nil
}

func InvalidOptions(message string) error {
	return fmt.Errorf("%w: %w", picsetgo.ErrInvalidEncodeOptions, Invalid("options", message, -1, -1, 0, 0))
}
