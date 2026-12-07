package openexr_test

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/openexr"
)

func TestIndependentReferencePixels(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/openexr/reference_pixels.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases map[string][]struct {
		X, Y int
		RGBA [4]float32
	}
	if err = json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for name, pixels := range cases {
		t.Run(name, func(t *testing.T) {
			img, err := picsetgo.Decode(fixture(t, name))
			if err != nil {
				t.Fatal(err)
			}
			raw := img.Image.(*openexr.FloatImage)
			for _, p := range pixels {
				r, g, b, a := raw.RGBAFloat32At(p.X, p.Y)
				for i, got := range [4]float32{r, g, b, a} {
					if math.Abs(float64(got-p.RGBA[i])) > 1e-6 {
						t.Fatalf("pixel(%d,%d) channel%d=%g, reference %g", p.X, p.Y, i, got, p.RGBA[i])
					}
				}
			}
		})
	}
}
