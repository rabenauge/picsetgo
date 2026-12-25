package fits

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// These 3x2 images were written by CFITSIO with [compress R], [compress G]
// and [compress G2]. The tiny float tiles use the fallback GZIP column.
func TestFpack(t *testing.T) {
	for _, name := range []string{"sampleR20", "sampleG20", "sampleG220", "sampleR-32"} {
		b, err := os.ReadFile("testdata/" + name + ".fz")
		if err != nil {
			t.Fatal(err)
		}
		e, err := (Decoder{}).CollectionEntries(b)
		if err != nil || len(e) != 1 {
			t.Fatal(name, err)
		}
		img, err := e[0].Decode(picsetgo.DecodeLimits{})
		if err != nil {
			t.Fatal(name, err)
		}
		for i, want := range []float64{32768, 44444, 65535, 0, 1, 32767} {
			if got, ok := img.Image.(*Image).PhysicalAt(i%3, i/3, 0); !ok || got != want {
				t.Fatalf("%s sample %d = %v", name, i, got)
			}
		}
		b[5764] = 0x7f
		if _, err := Decode(bytes.NewReader(b)); err == nil && name != "sampleR-32" {
			t.Fatal("invalid heap offset")
		}
	}
}
func TestExport(t *testing.T) {
	src := image.NewGray16(image.Rect(3, 5, 5, 7))
	src.SetGray16(3, 5, color.Gray16{Y: 43210})
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "fits", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 5760 || !bytes.Equal(data[2880:2888], []byte{128, 0, 128, 0, 40, 202, 128, 0}) {
		t.Fatal("wrong bytes")
	}
	img, err := DecodeHDU(bytes.NewReader(data), 0, 0)
	if err != nil || img.At(0, 0) != src.At(3, 5) {
		t.Fatal(err)
	}
	b := primary(-64, bytes.Repeat([]byte{0x3f, 0xee, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}, 2), "BSCALE  = 2", "BZERO   = 1")
	im, err := DecodeHDU(bytes.NewReader(b), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	out, err := picsetgo.EncodeBytes(im, "fits", nil)
	if err != nil || !bytes.Equal(out[2880:], b[2880:]) || !bytes.Contains(out, []byte("BSCALE")) {
		t.Fatal(err)
	}
}

// CFITSIO compressed 80x2 samples (i*i)%131, including quantization for Float32.
func TestRiceBlocks(t *testing.T) {
	for _, name := range []string{"rice8", "rice16", "rice32", "rice-32"} {
		b, err := os.ReadFile("testdata/" + name + ".fz")
		if err != nil {
			t.Fatal(err)
		}
		im, err := DecodeHDU(bytes.NewReader(b), 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 160 {
			want := float64((i * i) % 131)
			if name == "rice-32" {
				switch i {
				case 0:
					want = 0.10241816192865372
				case 80:
					want = 112.18710327148438
				default:
					continue
				}
			}
			if got, ok := im.Image.(*Image).PhysicalAt(i%80, 1-i/80, 0); !ok || got != want {
				t.Fatalf("%s %d: %v != %v", name, i, got, want)
			}
		}
	}
}

func TestFITSDisplayRoundtrip(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
	want := color.NRGBA64{R: 0x1111, G: 0x4444, B: 0x8888, A: 0xffff}
	src.SetNRGBA64(0, 0, want)
	for _, bits := range []int{8, 16, 32, 64, -32, -64} {
		opts := &EncodeOptions{Bitpix: bits, Keywords: map[string][]string{"OBJECT": {"M 42"}, "FILTER": {"H-alpha"}}}
		data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "fits", &picsetgo.EncodeOptions{FormatOptions: opts})
		if err != nil {
			t.Fatal(err)
		}
		im, err := DecodeHDU(bytes.NewReader(data), 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := im.At(0, 0); got != want || im.Meta["fits"].(Header).Keywords["FILTER"][0] != "H-alpha" {
			t.Errorf("BITPIX %d: %v", bits, got)
		}
	}
}
