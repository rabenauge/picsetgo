package koala

import (
	"fmt"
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
	info.Extensions = []string{".koa", ".kla"}
	info.MimeTypes = []string{"image/x-koala"}
	return picsetgo.ExportFormatInfo{FormatInfo: info, MaxBitDepth: 8}
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, value any) error {
	options, err := nativeexport.C64Options(value)
	if err != nil {
		return err
	}
	b := img.Bounds()
	if b.Dy() != 200 || (b.Dx() != 160 && b.Dx() != 320) {
		return nativeexport.Invalid("dimensions", "Koala requires 160x200 logical or 320x200 paired physical pixels", -1, -1, 0, 0)
	}
	sourceScale := b.Dx() / 160
	scratch := nativeexport.BorrowC64Scratch()
	defer scratch.Release()
	codes, err := scratch.C64Codes(img, options, exportPalette)
	if err != nil {
		return err
	}
	if b.Dx() == 320 {
		for y := 0; y < 200; y++ {
			for x := 0; x < 160; x++ {
				left := codes[y*320+x*2]
				if left != codes[y*320+x*2+1] {
					return nativeexport.Invalid("c64-pixel-pair", "physical pixel pair has different native colors", x*2, y, 2, 1)
				}
				codes[y*160+x] = left
			}
		}
		codes = codes[:160*200]
	}
	masks := nativeexport.C64CellMasks(codes, 160, 4)
	candidates := uint16(0xffff)
	for cell, mask := range masks {
		count := bits.OnesCount16(mask)
		if count > 4 {
			return nativeexport.Invalid("c64-cell-colors", "Multicolor cell has more than four native colors", (cell%40)*4*sourceScale, (cell/40)*8, 4*sourceScale, 8)
		}
		if count == 4 {
			candidates &= mask
		}
	}
	if candidates == 0 {
		return nativeexport.Invalid("c64-background", "no global background satisfies every Multicolor cell", -1, -1, 160*sourceScale, 200)
	}
	background := byte(bits.TrailingZeros16(candidates))
	if options.Background != nil {
		background = *options.Background
		if background > 15 {
			return fmt.Errorf("%w: %w", picsetgo.ErrInvalidEncodeOptions, nativeexport.Invalid("c64-background", "background code must be between 0 and 15", -1, -1, 0, 0))
		}
	}
	data := scratch.Output[:10003]
	data[1], data[10002] = 0x60, background
	for cell, mask := range masks {
		remaining := mask &^ (1 << background)
		if bits.OnesCount16(remaining) > 3 {
			return nativeexport.Invalid("c64-cell-colors", "chosen background leaves more than three local colors", (cell%40)*4*sourceScale, (cell/40)*8, 4*sourceScale, 8)
		}
		local := [3]byte{background, background, background}
		for i := 0; remaining != 0; i++ {
			code := bits.TrailingZeros16(remaining)
			local[i] = byte(code)
			remaining &^= 1 << code
		}
		data[8002+cell], data[9002+cell] = local[0]<<4|local[1], local[2]
		for row := 0; row < 8; row++ {
			var packed byte
			for x := 0; x < 4; x++ {
				code := codes[((cell/40)*8+row)*160+(cell%40)*4+x]
				var pair byte
				if code != background {
					for i, color := range local {
						if color == code {
							pair = byte(i + 1)
							break
						}
					}
				}
				packed |= pair << (6 - 2*x)
			}
			data[2+cell*8+row] = packed
		}
	}
	return nativeexport.Write(w, data)
}
