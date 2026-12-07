package iff

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestIndexedILBMResaveKeepsSourceProfile(t *testing.T) {
	// Eight AGA bitplanes, exact RGB8 registers and a Hires page wider than Lowres.
	// Registers 1 and 2 deliberately have the same color.
	const w, rb = 641, 82
	pal := make([]byte, 256*3)
	copy(pal, []byte{0, 0, 0, 5, 15, 23, 5, 15, 23})
	pal[765] = 201
	for _, mask := range []byte{maskNone, maskHasMask, maskHasTransparent} {
		body := make([]byte, rb*8)
		setPixelValue(body, rb, 8, 0, 2)
		setPixelValue(body, rb, 8, 1, 1)
		if mask == maskHasMask {
			body = append(body, make([]byte, rb)...)
			body[rb*8] = 0x40
		}
		data := makeIFFBitmapForTestWithMasking(t, "ILBM", w, 1, 8, mask, 2, 0x29004, 0, pal, body)
		im, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, opts := range []*picsetgo.EncodeOptions{nil, {Animation: picsetgo.AnimationFirstFrame, FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: "byterun1"}}} {
			out, err := picsetgo.EncodeBytes(im, "ilbm", opts)
			if err != nil {
				t.Fatal(err)
			}
			in, saved := exportChunks(t, data), exportChunks(t, out)
			for _, key := range []string{"CAMG", "CMAP"} {
				if !bytes.Equal(in[key], saved[key]) {
					t.Fatalf("mask %d: %s changed", mask, key)
				}
			}
			wantHeader := bytes.Clone(in["BMHD"])
			if opts != nil {
				wantHeader[10] = 1
			}
			if !bytes.Equal(wantHeader, saved["BMHD"]) {
				t.Fatalf("mask %d: BMHD changed", mask)
			}
			p, err := parse(out)
			if err != nil {
				t.Fatal(err)
			}
			raw, _, _, _, err := preparePlanarBody(p)
			if err != nil || !bytes.Equal(raw, body) {
				t.Fatalf("mask %d: indices / mask changed: %v", mask, err)
			}
		}
		if _, err := picsetgo.EncodeBytes(im, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Hardware: "ocs"}}); err == nil {
			t.Fatal("explicit OCS profile accepted wide AGA bitmap")
		}
	}
}

func TestIndexedILBMSaveImplicitRegisters(t *testing.T) {
	for _, palette := range [][]byte{nil, {1, 2, 3, 4, 5, 6}} {
		data := makeILBMForTest(t, 1, 1, 4, 0, palette, []byte{0, 0, 0, 0, 0, 0, 0x80, 0})
		im, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		out, err := picsetgo.EncodeBytes(im, "ilbm", nil)
		if err != nil {
			t.Fatal(err)
		}
		src, saved := exportChunks(t, data), exportChunks(t, out)
		for _, k := range []string{"BMHD", "CAMG", "CMAP", "BODY"} {
			if !bytes.Equal(src[k], saved[k]) {
				t.Fatalf("palette %v: changed %s", palette, k)
			}
		}
		raster := im.Image.(*image.Paletted)
		raster.Palette[8] = color.RGBA{R: 3, G: 15, B: 9, A: 255}
		out, err = picsetgo.EncodeBytes(im, "ilbm", nil)
		if err != nil {
			t.Fatal(err)
		}
		again, err := picsetgo.Decode(out)
		if err != nil {
			t.Fatal(err)
		}
		if got := again.At(0, 0); got != raster.At(0, 0) {
			t.Fatalf("edited register 8: got %v want %v", got, raster.At(0, 0))
		}
	}
}

func TestCroppedAGAILBMResave(t *testing.T) {
	const camg = 0x29000
	const width, rowBytes = 641, 82
	crop := image.Rect(17, 1, 640, 3)
	palette := make([]byte, 256*3)
	copy(palette[3:], []byte{5, 15, 23, 5, 15, 23})
	palette[765] = 201
	for _, masked := range []bool{false, true} {
		planes, masking := 8, byte(maskNone)
		if masked {
			planes++
			masking = maskHasMask
		}
		row := make([]byte, rowBytes*planes)
		setPixelValue(row, rowBytes, 8, 17, 2)
		setPixelValue(row, rowBytes, 8, 18, 1)
		setPixelValue(row, rowBytes, 8, 639, 255)
		if masked {
			row[8*rowBytes+2] = 0x20 // x=18 visible, x=17 hidden
		}
		data := makeIFFBitmapForTestWithMasking(t, "ILBM", width, 3, 8, masking, 0, camg, 0, palette, bytes.Repeat(row, 3))
		src, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		src.Image = src.Image.(interface {
			SubImage(image.Rectangle) image.Image
		}).SubImage(crop)
		out, err := picsetgo.EncodeBytes(src, "ilbm", nil)
		if err != nil {
			t.Fatal(err)
		}
		parts := exportChunks(t, out)
		if !bytes.Equal(parts["CMAP"], palette) || !bytes.Equal(parts["CAMG"], []byte{0, 2, 0x90, 0}) || parts["BMHD"][8] != 8 {
			t.Fatal("lost AGA mode, palette or bitplanes")
		}
		got, err := picsetgo.Decode(out)
		if err != nil {
			t.Fatal(err)
		}
		if got.Bounds().Size() != crop.Size() || got.Meta["masking"] != int(masking) {
			t.Fatalf("wrong size or mask: %v", got.Meta)
		}
		for y := range crop.Dy() {
			for x := range crop.Dx() {
				if got.At(x, y) != src.At(x+crop.Min.X, y+crop.Min.Y) {
					t.Fatalf("cropped pixel (%d,%d) differs", x, y)
				}
			}
		}
		savedRowBytes := (crop.Dx() + 15) / 16 * 2
		if idx := pixelBits(parts["BODY"], 0, savedRowBytes, 8, 0); idx != 2 {
			t.Fatalf("lost duplicate palette index at the crop origin: %d", idx)
		}
	}
}
