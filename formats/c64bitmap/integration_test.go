package c64bitmap

import (
	"bytes"
	"context"
	"image"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

func TestConvertedExportsThroughExistingDecoders(t *testing.T) {
	cases, _ := fixture(t)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			source := &image.NRGBA{Pix: c.SourceRGBA, Stride: c.Expected.Width * 4, Rect: image.Rect(0, 0, c.Expected.Width, c.Expected.Height)}
			r, err := ConvertContext(context.Background(), source, options(c))
			if err != nil {
				t.Fatal(err)
			}
			for _, encoded := range c.Encoded {
				if encoded.Format == "c64.raw" {
					continue
				} // explicit companions are required for RAW
				var out bytes.Buffer
				if err := EncodeContext(context.Background(), &out, r, encoded.Format); err != nil {
					t.Fatal(err)
				}
				decoded, err := picsetgo.Decode(out.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				wantFormat := map[string]string{"c64.koala": "koala", "c64.doodle": "doodle", "c64.art-studio": "artstudio"}[encoded.Format]
				if decoded.Format != wantFormat {
					t.Fatalf("%s decoded as %s", encoded.Format, decoded.Format)
				}
				pixels, ok := decoded.Image.(*image.Paletted)
				if !ok {
					t.Fatalf("%s lost native palette indices", encoded.Format)
				}
				scale := 1
				if encoded.Format == "c64.koala" {
					scale = 2
				}
				if pixels.Bounds().Dx() != r.Width*scale || pixels.Bounds().Dy() != r.Height {
					t.Fatalf("unexpected %s dimensions %v", encoded.Format, pixels.Bounds())
				}
				for y := 0; y < r.Height; y++ {
					for x := 0; x < r.Width; x++ {
						for dx := 0; dx < scale; dx++ {
							if pixels.ColorIndexAt(x*scale+dx, y) != r.Indices[y*r.Width+x] {
								t.Fatalf("%s pixel(%d,%d) lost native code", encoded.Format, x, y)
							}
						}
					}
				}
			}
		})
	}
}
