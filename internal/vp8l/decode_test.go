package vp8l_test

import (
	"bytes"
	"image"
	"math/rand/v2"
	"testing"

	webpenc "github.com/mayahiro/go-webp"
	"github.com/rabenauge/picsetgo/internal/vp8l"
	reference "golang.org/x/image/vp8l"
)

func TestLosslessMatchesReference(t *testing.T) {
	random := rand.NewChaCha8([32]byte{9})
	for _, size := range []image.Point{{1, 1}, {1, 73}, {133, 1}, {193, 177}} {
		for mode := range 4 {
			src := image.NewNRGBA(image.Rectangle{Max: size})
			random.Read(src.Pix)
			for i := 0; i < len(src.Pix); i += 4 {
				x, y := byte(i/4%size.X), byte(i/src.Stride)
				switch mode {
				case 0:
					copy(src.Pix[i:], []byte{x + y, x * 2, y * 3, x ^ y})
				case 1:
					copy(src.Pix[i:], []byte{x % 3, y % 2, 7, 255})
				case 2:
					clear(src.Pix[i : i+4])
				}
			}
			var buf bytes.Buffer
			if err := webpenc.Encode(&buf, src, nil); err != nil {
				t.Fatal(err)
			}
			p := buf.Bytes()
			if string(p[12:16]) != "VP8L" {
				t.Fatal("expected simple VP8L")
			}
			p = p[20:]
			want, err := reference.Decode(bytes.NewReader(p))
			if err != nil {
				t.Fatal(err)
			}
			got, err := vp8l.Decode(p[5:], size.X, size.Y)
			if err != nil || !bytes.Equal(got.(*image.NRGBA).Pix, want.(*image.NRGBA).Pix) {
				t.Fatalf("%v mode %d: %v", size, mode, err)
			}
			for _, n := range []int{5, 5 + (len(p)-5)/2} {
				if _, err := vp8l.Decode(p[5:n], size.X, size.Y); err == nil {
					t.Fatal("accepted truncated data")
				}
			}
		}
	}
}
