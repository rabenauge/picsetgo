package previewscale

import (
	"bytes"
	"image"
	"image/color"
	"math/rand/v2"
	"testing"

	"golang.org/x/image/draw"
)

func TestShrinkMatchesApproxBiLinear(t *testing.T) {
	r := image.Rect(-5, 3, 64, 46)
	rng := rand.New(rand.NewPCG(123, 456))
	fill := func(b []byte) {
		for i := range b {
			b[i] = byte(rng.Uint32())
		}
	}
	src := image.NewNRGBA(r)
	deep := image.NewNRGBA64(r)
	gray := image.NewGray(r)
	rgba := image.NewRGBA(r)
	jpg := image.NewYCbCr(r, image.YCbCrSubsampleRatio420)
	pal := image.NewPaletted(r, color.Palette{color.Transparent, color.White, color.Black, color.NRGBA{255, 127, 32, 63}})
	for _, b := range [][]byte{src.Pix, deep.Pix, gray.Pix, jpg.Y, jpg.Cb, jpg.Cr} {
		fill(b)
	}
	draw.Draw(rgba, r, src, r.Min, draw.Src)
	for i := range pal.Pix {
		pal.Pix[i] = byte(i % len(pal.Palette))
	}
	// Include strided subimages, a single-pixel axis and an At-only source.
	sub := r.Inset(2)
	for _, img := range []image.Image{
		src.SubImage(sub), deep.SubImage(sub), rgba, gray, jpg, pal, struct{ image.Image }{src},
		src.SubImage(image.Rect(3, 3, 4, 45)), image.NewNRGBA(r),
	} {
		size := img.Bounds().Size()
		for _, out := range []image.Point{
			{1, 1}, {max(size.X/2, 1), size.Y / 2}, {size.X, 3}, {1, size.Y},
			{max(size.X-1, 1), size.Y - 1},
		} {
			want := image.NewNRGBA(image.Rectangle{Max: out})
			draw.ApproxBiLinear.Scale(want, want.Bounds(), img, img.Bounds(), draw.Src, nil)
			got := Shrink(img, out)
			if got.Bounds() != want.Bounds() || !bytes.Equal(got.Pix, want.Pix) {
				t.Errorf("%T %v -> %v differs from ApproxBiLinear", img, img.Bounds(), out)
			}
		}
	}
}

func TestRowsMatchShrink(t *testing.T) {
	for _, size := range []image.Point{{1, 37}, {43, 1}, {43, 37}} {
		src := image.NewNRGBA(image.Rectangle{Max: size})
		rand.NewChaCha8([32]byte{13}).Read(src.Pix)
		for _, box := range []image.Point{{1, 1}, {17, 17}, {31, 3}, {5, 9}, {42, 36}} {
			dst := Fit(size, box)
			r := NewRows(size, dst)
			for y := range size.Y {
				if r.Needed() {
					copy(r.Current.Pix, src.Pix[y*src.Stride:])
				}
				r.Commit()
			}
			if !bytes.Equal(r.Output.Pix, Shrink(src, dst).Pix) {
				t.Fatalf("source %v target %v", size, dst)
			}
		}
	}
}
