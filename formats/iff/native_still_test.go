package iff

import (
	"bytes"
	"image/color"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestNativeStillFromANIM(t *testing.T) {
	for _, name := range []string{"Tie.iff", "anim5_opaque.iff", "anim5_transparent.iff"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("../../testimgs/iff/" + name)
			if err != nil {
				t.Fatal(err)
			}
			forms, err := animILBMForms(data)
			if err != nil {
				t.Fatal(err)
			}
			src := exportChunks(t, forms[0])
			im, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			out, err := picsetgo.EncodeBytes(im, "ilbm", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationFirstFrame})
			if err != nil {
				t.Fatal(err)
			}
			still := exportChunks(t, out)
			for _, key := range []string{"CAMG", "CMAP"} {
				if !bytes.Equal(src[key], still[key]) {
					t.Errorf("%s changed", key)
				}
			}
			header := bytes.Clone(src["BMHD"])
			header[10] = 0
			if !bytes.Equal(header, still["BMHD"]) {
				t.Errorf("bitmap geometry, depth or mask changed")
			}
			got, err := picsetgo.Decode(out)
			if err != nil {
				t.Fatal(err)
			}
			for y := range im.Bounds().Dy() {
				for x := range im.Bounds().Dx() {
					if color.NRGBAModel.Convert(im.At(x, y)) != color.NRGBAModel.Convert(got.At(x, y)) {
						t.Fatalf("first frame pixel changed at %d,%d", x, y)
					}
				}
			}
		})
	}
}

func TestNativeStillWideAGA(t *testing.T) {
	const rb = 82 // one row of a 641-pixel plane
	body := make([]byte, 2*8*rb)
	body[7*rb], body[8*rb+1] = 0x80, 0x20
	pal := make([]byte, 256*3)
	pal[3], pal[128*3] = 23, 169
	for _, kind := range []string{"ACBM", "ANIM"} {
		t.Run(kind, func(t *testing.T) {
			var data []byte
			if kind == "ACBM" {
				abit := make([]byte, len(body))
				abit[7*2*rb], abit[rb+1] = 0x80, 0x20
				data = makeIFFBitmapForTest(t, kind, 641, 2, 8, 0x29004, 0, pal, abit)
			} else {
				data = animTestFile(makeIFFBitmapForTest(t, "ILBM", 641, 2, 8, 0x29004, 0, pal, body))
			}
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			clear(data)
			out, err := picsetgo.EncodeBytes(img, "ilbm", &picsetgo.EncodeOptions{Animation: picsetgo.AnimationFirstFrame})
			if err != nil {
				t.Fatal(err)
			}
			c := exportChunks(t, out)
			if c["BMHD"][8] != 8 || !bytes.Equal(c["CAMG"], []byte{0, 2, 0x90, 4}) || !bytes.Equal(c["CMAP"], pal) || !bytes.Equal(c["BODY"], body) {
				t.Fatal("AGA mode, bitplanes or palette changed")
			}
		})
	}
}

func TestBrushGrabRoundTrip(t *testing.T) {
	for _, grab := range [][]byte{{0, 3, 0, 5}, {0xff, 0xff, 0x80, 0}, {0, 0, 0, 0}} {
		data := annotatedBitmap(t, "ILBM", 1, []testChunk{{"GRAB", grab}})
		im, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		out, err := picsetgo.EncodeBytes(im, "ilbm", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := exportChunks(t, out)["GRAB"]; !bytes.Equal(got, grab) {
			t.Fatalf("GRAB = %x, want %x", got, grab)
		}
		im.Meta["grabX"], im.Meta["grabY"] = -7, 32767
		out, err = picsetgo.EncodeBytes(im, "ilbm", nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := exportChunks(t, out)["GRAB"]; !bytes.Equal(got, []byte{255, 249, 127, 255}) {
			t.Fatalf("edited GRAB = %x", got)
		}
		delete(im.Meta, "grabY")
		if _, err := picsetgo.EncodeBytes(im, "ilbm", nil); err == nil {
			t.Fatal("accepted incomplete GRAB")
		}
	}
}
