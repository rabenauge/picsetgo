package jpegls_test

import (
	"bytes"
	"encoding/base64"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/jpegls"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestSampleInterleave(t *testing.T) {
	// CharLS 2.4.2 gradient, NEAR=1. Zero residuals at interruptions must
	// not increment the negative residual counter shared by R, G and B.
	b, _ := base64.StdEncoding.DecodeString("/9j/9wARCAAFAAwDAREAAhEAAxEA/9oADAMBAAIAAwABAgDJK+rfV/VklckvJLyS6uyS8kvJL/f8kvJLySSnv/yvleD/2Q==")
	img, err := jpegls.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for y := range 5 {
		for x := range 12 {
			p := img.At(x, y).(color.NRGBA)
			for _, v := range []byte{p.R, p.G, p.B} {
				if int(v) < x+y-1 || int(v) > x+y+1 {
					t.Fatal(x, y, p)
				}
			}
		}
	}
	if p := img.At(0, 2); p != (color.NRGBA{3, 1, 1, 255}) {
		t.Fatal(p)
	}
	// 16-bit RGB, sample i has value i*3029.
	b, _ = base64.StdEncoding.DecodeString("/9j/9wAREAACAAMDAREAAhEAAxEA//gADQH//wASAEMBFABA/9oADAMBAAIAAwAAAgBAAAHVA9UAABv4AAG/Sb7Jvkm9yb1AAAAAAAB1PkAAAAAAAHU+RU+Mb6RvhG9gAAb+Jvwm+v/Z")
	img, err = jpegls.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		v := uint16(i * 3 * 3029)
		if p := img.At(i%3, i/3); p != (color.NRGBA64{v, v + 3029, v + 6058, 65535}) {
			t.Fatal(i, p)
		}
	}
}

func TestJLSMarkers(t *testing.T) {
	b := testfixture.JPEGLS()
	// A JPEG-LS marker inside APP1 is not the frame marker.
	if (jpegls.Decoder{}).Match([]byte("\xff\xd8\xff\xe1\x00\x04\xff\xf7\xff\xc0")) {
		t.Fatal("matched APP1 payload")
	}
	cfg, err := jpegls.DecodeConfig(bytes.NewReader(b[:35]))
	if err != nil || cfg.Width != 3 || cfg.Height != 2 {
		t.Fatal(cfg, err)
	}
	for n := range len(b) {
		if _, err := jpegls.Decode(bytes.NewReader(b[:n])); err == nil {
			t.Fatal("accepted truncation", n)
		}
	}
	for pos, value := range map[int]byte{6: 1, 10: 0, 13: 0x21, 15: 1, 26: 2, 27: 1, 33: 3, 34: 1, 35: 255} {
		bad := bytes.Clone(b)
		bad[pos] = value
		if _, err := jpegls.Decode(bytes.NewReader(bad)); err == nil {
			t.Fatal("accepted invalid byte at", pos)
		}
	}
}

func FuzzJPEGLS(f *testing.F) {
	f.Add(testfixture.JPEGLS())
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = (jpegls.Decoder{}).DecodeLimited(b, picsetgo.DecodeLimits{MaxPixels: 1 << 16, MaxInputBytes: 1 << 16})
	})
}
