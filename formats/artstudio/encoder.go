package artstudio

import (
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

var exportPalette = c64Palette()

type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (Decoder{}).FormatInfo()
	info.Extensions = []string{".art"}
	info.MimeTypes = []string{"image/x-artstudio"}
	return picsetgo.ExportFormatInfo{FormatInfo: info, MaxBitDepth: 8}
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, value any) error {
	options, err := nativeexport.C64Options(value)
	if err != nil {
		return err
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 200 {
		return nativeexport.Invalid("dimensions", "Art Studio requires 320x200 pixels", -1, -1, 0, 0)
	}
	if options.Background != nil {
		return nativeexport.InvalidOptions("Hires cells have local colors, not a shared background option")
	}
	scratch := nativeexport.BorrowC64Scratch()
	defer scratch.Release()
	codes, err := scratch.C64Codes(img, options, exportPalette)
	if err != nil {
		return err
	}
	masks := nativeexport.C64CellMasks(codes, 320, 8)
	data := scratch.Output[:nativeFileSize]
	data[1] = 0x20
	for cell, mask := range masks {
		if bits.OnesCount16(mask) > 2 {
			return nativeexport.Invalid("c64-cell-colors", "Hires cell has more than two native colors", (cell%40)*8, (cell/40)*8, 8, 8)
		}
		background := byte(bits.TrailingZeros16(mask))
		foreground := background
		if rest := mask &^ (1 << background); rest != 0 {
			foreground = byte(bits.TrailingZeros16(rest))
		}
		data[8002+cell] = foreground<<4 | background
		for row := 0; row < 8; row++ {
			var packed byte
			for x := 0; x < 8; x++ {
				if codes[((cell/40)*8+row)*320+(cell%40)*8+x] == foreground && foreground != background {
					packed |= 0x80 >> x
				}
			}
			data[2+cell*8+row] = packed
		}
	}
	return nativeexport.Write(w, data)
}
