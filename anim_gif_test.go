package picsetgo_test

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestIFFANIMToAnimatedGIF(t *testing.T) {
	for _, variant := range []string{"opaque", "transparent"} {
		t.Run(variant, func(t *testing.T) {
			path := filepath.Join("testimgs", "iff", "anim5_"+variant+".iff")
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := picsetgo.DecodeFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Format != "anim" || len(decoded.Frames) != 3 {
				t.Fatalf("format=%s frames=%d", decoded.Format, len(decoded.Frames))
			}
			data, err := picsetgo.EncodeGIF(decoded)
			if err != nil {
				t.Fatal(err)
			}
			g, err := gif.DecodeAll(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if len(g.Image) != 3 || g.Config.Width != 8 || g.Config.Height != 2 || g.LoopCount != 0 {
				t.Fatalf("GIF frames=%d canvas=%dx%d loop=%d", len(g.Image), g.Config.Width, g.Config.Height, g.LoopCount)
			}
			canvas := image.NewNRGBA(image.Rect(0, 0, 8, 2))
			// Composite two playback cycles according to the exported disposal
			// instructions. Comparing raw frames alone would miss pixel trails.
			for cycle := 0; cycle < 2; cycle++ {
				for i, frame := range g.Image {
					if g.Delay[i] != []int{20, 10, 5}[i] {
						t.Fatalf("frame%d delay=%d", i, g.Delay[i])
					}
					previous := image.NewNRGBA(canvas.Bounds())
					copy(previous.Pix, canvas.Pix)
					draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
					for y := 0; y < 2; y++ {
						for x := 0; x < 8; x++ {
							want := color.NRGBA{A: 255}
							if variant == "transparent" {
								want = color.NRGBA{}
								if _, _, _, a := frame.At(x, y).RGBA(); x != i && a != 0 {
									t.Fatalf("frame%d background (%d,%d) lost transparency", i, x, y)
								}
							}
							if x == i {
								want = color.NRGBA{R: 200, G: 50, B: 100, A: 255}
								if i == 2 {
									want = color.NRGBA{R: 25, G: 75, B: 225, A: 255}
								}
							}
							if got := canvas.NRGBAAt(x, y); got != want {
								t.Fatalf("cycle%d frame%d pixel(%d,%d)=%v, want %v", cycle, i, x, y, got, want)
							}
						}
					}
					switch g.Disposal[i] {
					case gif.DisposalPrevious:
						canvas = previous
					case gif.DisposalBackground:
						draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
					}
				}
			}
			current, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(current, original) {
				t.Fatalf("conversion changed the IFF file: %v", err)
			}
		})
	}
}
