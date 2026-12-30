package jpeg420

import (
	"bytes"
	"image"
	"image/jpeg"
	"math"
	"os"
	"testing"
)

func TestReducedIDCT(t *testing.T) {
	// Compare with the separable cosine definition of the low-pass IDCT.
	for shift := uint(1); shift <= 3; shift++ {
		size := 8 >> shift
		scale := func(x, k int) float64 {
			if k == 0 {
				return 1
			}
			return math.Sqrt2 * math.Cos(float64((2*x+1)*k)*math.Pi/float64(2*size))
		}
		var b block
		for i := range b {
			b[i] = int32(i*17%89) - 41
		}
		var got [64]byte
		in := b
		reducedIDCT(&in, shift, got[:], 8)
		for y := range size {
			for x := range size {
				want := 128.0
				for v := range size {
					for u := range size {
						want += float64(b[v*8+u]) * scale(x, u) * scale(y, v) / 8
					}
				}
				if math.Abs(float64(got[y*8+x])-want) > 1 {
					t.Fatalf("size %d pixel (%d,%d) = %d, want %.2f", size, x, y, got[y*8+x], want)
				}
			}
		}
	}
}

func TestReducedScans(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 513, 319))
	for i := range src.Pix {
		src.Pix[i] = byte(i*37 + i/11)
	}
	baseline, _ := encode(t, src, 91)
	progressive, err := os.ReadFile("testdata/progressive.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{baseline, progressive} {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for _, factor := range []int{2, 4, 8} {
			out := image.Pt(cfg.Width/factor, cfg.Height/factor)
			want := image.Pt((cfg.Width+factor-1)/factor, (cfg.Height+factor-1)/factor)
			got := DecodeTo(data, cfg, out)
			if got == nil || got.Rect.Size() != want {
				t.Fatalf("missed reduction %d", factor)
			}
			if DecodeTo(data[:len(data)-1], cfg, out) != nil {
				t.Fatal("missing EOI accepted")
			}
		}
	}
}
