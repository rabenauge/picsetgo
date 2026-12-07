package doodle

import (
	"io"
	"reflect"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

type Encoder struct{}

var exportPalette = doodlePalette()

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{FormatInfo: (Decoder{}).FormatInfo(), MaxBitDepth: 8}
}

// Encode writes exact Doodle Hires data without resizing or reducing colors.
// Native decoded indices are preserved; padding and trailer bytes are zeroed.
func (Encoder) Encode(w io.Writer, img *picsetgo.Image, value any) error {
	opts, err := nativeexport.C64Options(value)
	if err != nil {
		return err
	}
	if nativeexport.NilWriter(w) || img == nil || isNil(img.Image) {
		return nativeexport.InvalidOptions("Doodle requires a writer and image")
	}
	if source, ok := img.Image.(interface{ Valid() bool }); ok && !source.Valid() {
		return nativeexport.InvalidOptions("source snapshot is closed")
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		return nativeexport.Invalid("dimensions", "Doodle requires 320x200 pixels", -1, -1, 0, 0)
	}
	if opts.Background != nil {
		return nativeexport.InvalidOptions("Hires cells have local colors, not a shared background option")
	}
	scratch := nativeexport.BorrowC64Scratch()
	defer scratch.Release()
	codes, err := scratch.C64Codes(img, opts, exportPalette)
	if err != nil {
		return err
	}
	data := scratch.Output[:9218]
	data[1] = 0x5c
	for cy := 0; cy < 25; cy++ {
		for cx := 0; cx < 40; cx++ {
			var counts [16]int
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					counts[codes[(cy*8+y)*320+cx*8+x]]++
				}
			}
			var selected [2]byte
			n := 0
			for code, count := range counts {
				if count == 0 {
					continue
				}
				if n == 2 {
					return nativeexport.Invalid("c64-cell-colors", "Hires cell has more than two native colors", cx*8, cy*8, 8, 8)
				}
				selected[n] = byte(code)
				n++
			}
			if n == 1 {
				selected[1] = selected[0]
			} else if counts[selected[1]] > counts[selected[0]] {
				selected[0], selected[1] = selected[1], selected[0]
			}
			cell := cy*40 + cx
			data[2+cell] = selected[1]<<4 | selected[0]
			for y := 0; y < 8; y++ {
				for x := 0; x < 8; x++ {
					if selected[0] != selected[1] && codes[(cy*8+y)*320+cx*8+x] == selected[1] {
						data[1026+cell*8+y] |= 0x80 >> x
					}
				}
			}
		}
	}
	return nativeexport.Write(w, data)
}

func isNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func, reflect.Chan:
		return v.IsNil()
	}
	return false
}
