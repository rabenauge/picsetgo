package vp8l

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

func TestFusedColor(t *testing.T) {
	random := rand.NewChaCha8([32]byte{4})
	const w, h = 35, 13
	tr := transform{oldWidth: w, bits: 3, pix: make([]byte, 4*nTiles(w, 3)*nTiles(h, 3))}
	random.Read(tr.pix)
	clear(tr.pix[0:4])
	src := make([]byte, 4*w*h)
	random.Read(src)
	want := bytes.Clone(src)
	for y := range h {
		for x := range w {
			i := 4 * (y*w + x)
			tile := 4 * ((y>>3)*5 + (x >> 3))
			mul := func(a, b byte) byte { return byte((int32(int8(a)) * int32(int8(b))) >> 5) }
			g := want[i+1]
			want[i] += mul(g, tr.pix[tile+2])
			want[i+2] += mul(g, tr.pix[tile+1]) + mul(want[i], tr.pix[tile])
		}
	}
	for _, add := range []bool{false, true} {
		tr.addGreen = add
		if add {
			inverseSubtractGreen(&tr, want, h)
		}
		if got := inverseCrossColor(&tr, bytes.Clone(src), h); !bytes.Equal(got, want) {
			t.Fatalf("cross-color mismatch with addGreen=%v", add)
		}
	}
}

func TestGradientTiles(t *testing.T) {
	const w, h = 23, 19
	tr := transform{oldWidth: w, bits: 2, pix: make([]byte, 4*nTiles(w, 2)*nTiles(h, 2))}
	for i := 1; i < len(tr.pix); i += 4 {
		tr.pix[i] = 12
	}
	src := make([]byte, 4*w*h)
	rand.NewChaCha8([32]byte{5}).Read(src)
	want := bytes.Clone(src)
	for i := range want {
		switch {
		case i < 4:
			if i == 3 {
				want[i] += 255
			}
		case i < 4*w:
			want[i] += want[i-4]
		case i%(4*w) < 4:
			want[i] += want[i-4*w]
		default:
			v := int(want[i-4]) + int(want[i-4*w]) - int(want[i-4*w-4])
			want[i] += byte(min(255, max(0, v)))
		}
	}
	if !bytes.Equal(inversePredictor(&tr, src, h), want) {
		t.Fatal("gradient mismatch")
	}
}

func TestPredictorTileRuns(t *testing.T) {
	const w, h = 41, 17
	tr := transform{oldWidth: w, bits: 3, pix: make([]byte, 4*nTiles(w, 3)*nTiles(h, 3))}
	for i := 1; i < len(tr.pix); i += 4 {
		tr.pix[i] = [...]byte{1, 7, 11, 12, 13}[(i/4)%5]
	}
	src := make([]byte, w*h*4)
	rand.NewChaCha8([32]byte{3}).Read(src)
	want := bytes.Clone(src)
	for y := 1; y < h; y++ {
		for x := 0; x < w; x++ {
			p := 4 * (y*w + x)
			top := p - 4*w
			if x == 0 {
				for c := range 4 {
					want[p+c] += want[top+c]
				}
				continue
			}
			switch tr.pix[4*((y>>3)*int(nTiles(w, 3))+(x>>3))+1] {
			case 1:
				for c := range 4 {
					want[p+c] += want[p-4+c]
				}
				continue
			case 7:
				for c := range 4 {
					want[p+c] += avg2(want[p-4+c], want[top+c])
				}
				continue
			case 12:
				for c := range 4 {
					want[p+c] += clampAddSubtractFull(want[p-4+c], want[top+c], want[top-4+c])
				}
				continue
			case 13:
				for c := range 4 {
					want[p+c] += clampAddSubtractHalf(avg2(want[p-4+c], want[top+c]), want[top-4+c])
				}
				continue
			}
			var l, u int32
			for c := range 4 {
				corner := int32(want[top-4+c])
				l += abs(corner - int32(want[top+c]))
				u += abs(corner - int32(want[p-4+c]))
			}
			ref := top
			if l < u {
				ref = p - 4
			}
			for c := range 4 {
				want[p+c] += want[ref+c]
			}
		}
	}
	predictRows(&tr, src, 1, h)
	if !bytes.Equal(src, want) {
		t.Fatal("predictor tile mismatch")
	}
}
