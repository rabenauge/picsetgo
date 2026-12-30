package main

import (
	"image"
	"image/color"
	"testing"
)

func TestMetrics(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(1, 0, color.NRGBA{255, 0, 0, 255})
	markTransparent(src)
	if src.Pix[1] == 0 || src.Pix[4] != 255 {
		t.Fatal("hidden color marker")
	}
	dst := image.NewNRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	if q, err := compare(src, dst); err != nil || q != (quality{psnr: "exact"}) {
		t.Fatalf("exact: %+v %v", q, err)
	}
	dst.Pix[0] = 255
	dst.Pix[7] = 3
	if q, err := compare(src, dst); err != nil || q != (quality{"7.78", 1, 1}) {
		t.Fatalf("changed: %+v %v", q, err)
	}
	if _, err := compare(src, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Fatal("accepted wrong size")
	}
}

func TestRoundtrip(t *testing.T) {
	for _, mode := range []string{"png", "webp", "jpeg", "webp85"} {
		src := image.NewNRGBA(image.Rect(0, 0, 11, 13))
		if mode == "jpeg" {
			for i := 3; i < len(src.Pix); i += 4 {
				src.Pix[i] = 255
			}
		}
		markTransparent(src)
		ns, p, err := encode(src, mode, 1)
		if err != nil || ns <= 0 {
			t.Fatalf("%s: %v", mode, err)
		}
		q, err := verify(src, mode, p)
		if err != nil || q.alpha != 0 || ((mode == "png" || mode == "webp") && q.psnr != "exact") {
			t.Fatalf("%s: %+v %v", mode, q, err)
		}
	}
}
