package rasterconvert

import (
	"context"
	"image"
	"image/color"
	"testing"
)

func TestPixelRejectsMissingPaletteEntry(t *testing.T) {
	for _, palette := range []color.Palette{nil, {color.Black}} {
		img := image.NewPaletted(image.Rect(0, 0, 1, 1), palette)
		img.Pix[0] = byte(len(palette))
		source, err := New(context.Background(), img, 16, 16)
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("missing palette entry caused panic: %v", r)
				}
			}()
			if _, err := source.Pixel(0, 0); err == nil {
				t.Error("missing palette entry accepted")
			}
		}()
	}
}
