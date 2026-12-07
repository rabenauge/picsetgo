package iff

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestPBMToILBMRetainsPaletteAndIndices(t *testing.T) {
	const w, h = 641, 2
	palette := make([]byte, 256*3)
	copy(palette[3:], []byte{5, 15, 23, 5, 15, 23})
	palette[765] = 201 // unused register
	for _, tc := range []struct {
		name string
		mask byte
	}{
		{"opaque", maskNone},
		{"mask plane", maskHasMask},
		{"transparent index", maskHasTransparent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantIndices := make([]byte, w*h)
			wantIndices[0], wantIndices[1], wantIndices[w-1], wantIndices[w] = 2, 1, 128, 2
			var body []byte
			for y := range h {
				body = append(body, wantIndices[y*w:(y+1)*w]...)
				body = append(body, 0xee) // PBM word padding
				if tc.mask == maskHasMask {
					mask := make([]byte, 82)
					mask[0], mask[80] = 0x40, 0x80
					body = append(body, mask...)
				}
			}
			// PBM is chunky even if the CAMG includes HAM or EHB flags.
			const camg = 0x29004
			compressed := tc.mask == maskHasMask
			var compression byte
			if compressed {
				body, compression = appendByteRunRow(nil, body), 1
			}
			data := makeIFFBitmapForTestWithMasking(t, "PBM ", w, h, 8, tc.mask, 2, camg|camgHAM|camgHalfBrite, compression, palette, body)
			src, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			clear(data)

			for _, opts := range []*picsetgo.EncodeOptions{nil, {Animation: picsetgo.AnimationFirstFrame, FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: "byterun1"}}} {
				data, err := picsetgo.EncodeBytes(src, "ilbm", opts)
				if err != nil {
					t.Fatal(err)
				}
				saved := exportChunks(t, data)
				if !bytes.Equal(saved["CMAP"], palette) || !bytes.Equal(saved["CAMG"], []byte{0, 2, 0x90, 4}) {
					t.Fatal("palette or CAMG changed")
				}
				out, err := picsetgo.Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				if out.Bounds() != image.Rect(0, 0, w, h) || out.Meta["planes"] != 8 || out.Meta["masking"] != int(tc.mask) {
					t.Fatalf("geometry, depth or masking changed: %v", out.Meta)
				}
				bitmap, err := parse(data)
				if err != nil {
					t.Fatal(err)
				}
				raw, rowBytes, stride, planes, err := preparePlanarBody(bitmap)
				if err != nil {
					t.Fatal(err)
				}
				for y := range h {
					for x := range w {
						if pixelBits(raw, y*stride, rowBytes, planes, x) != int(wantIndices[y*w+x]) {
							t.Fatalf("palette index changed at (%d,%d)", x, y)
						}
						if color.NRGBAModel.Convert(out.At(x, y)) != color.NRGBAModel.Convert(src.At(x, y)) {
							t.Fatalf("pixel or transparency changed at (%d,%d)", x, y)
						}
					}
				}
			}
		})
	}
}

func TestPBMToILBMRetainsImplicitGrayscale(t *testing.T) {
	for _, palette := range [][]byte{nil, {11, 23, 42}} {
		src, err := picsetgo.Decode(makeIFFBitmapForTest(t, "PBM ", 2, 1, 8, 0, 0, palette, []byte{0, 128}))
		if err != nil {
			t.Fatal(err)
		}
		data, err := picsetgo.EncodeBytes(src, "ilbm", nil)
		if err != nil {
			t.Fatal(err)
		}
		out, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		p := out.Image.(*image.Paletted)
		if !bytes.Equal(p.Pix, []byte{0, 128}) || p.At(0, 0) != src.At(0, 0) || p.At(1, 0) != src.At(1, 0) {
			t.Fatal("implicit palette or pixel indices changed")
		}
	}
}
