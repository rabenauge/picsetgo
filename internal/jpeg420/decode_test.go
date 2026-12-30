package jpeg420

import (
	"bytes"
	"image"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"testing"
)

func encode(t testing.TB, src image.Image, quality int) ([]byte, image.Config) {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), cfg
}

func comparePlanes(t testing.TB, data []byte, got *image.YCbCr) {
	t.Helper()
	want, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("fast path accepted invalid JPEG: %v", err)
	}
	w, ok := want.(*image.YCbCr)
	if !ok || got.Rect != w.Rect || got.SubsampleRatio != w.SubsampleRatio ||
		got.YStride != w.YStride || got.CStride != w.CStride ||
		!bytes.Equal(got.Y, w.Y) || !bytes.Equal(got.Cb, w.Cb) || !bytes.Equal(got.Cr, w.Cr) {
		t.Fatalf("JPEG planes differ from image/jpeg (%v)", got.Rect)
	}
}

func TestBaselineMatchesGo(t *testing.T) {
	random := rand.NewChaCha8([32]byte{7})
	for _, size := range []image.Point{{256, 256}, {513, 131}, {257, 271}, {17, 4097}} {
		src := image.NewRGBA(image.Rectangle{Max: size})
		for _, quality := range []int{1, 35, 85, 100} {
			if quality != 1 {
				random.Read(src.Pix)
				for i := 3; i < len(src.Pix); i += 4 {
					src.Pix[i] = 255
				}
			}
			data, cfg := encode(t, src, quality)
			got := Decode(data, cfg)
			if got == nil {
				t.Fatalf("fast path missed %v at quality %d", size, quality)
			}
			comparePlanes(t, data, got)
		}
	}
}

func TestProgressive(t *testing.T) {
	data, err := os.ReadFile("testdata/progressive.jpg")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	got := Decode(data, cfg)
	if got == nil {
		t.Fatal("missed ten-scan 4:2:0 JPEG")
	}
	comparePlanes(t, data, got)
	for _, spec := range progression {
		p := bytes.Clone(data)
		i := bytes.Index(p, []byte(spec))
		if i < 0 || Decode(p[:i], cfg) != nil {
			t.Fatal("missing or truncated scan")
		}
		p[i+len(spec)-1] ^= 1
		if Decode(p, cfg) != nil {
			t.Fatal("accepted different scan progression")
		}
	}
	if Decode(data[:len(data)-1], cfg) != nil {
		t.Fatal("missing end marker")
	}
}

func TestFallback(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 256, 256))
	data, cfg := encode(t, src, 85)
	for _, n := range []int{0, 1, 3, 7, 90, len(data) / 2, len(data) - 2, len(data) - 1} {
		if Decode(data[:n], cfg) != nil {
			t.Fatalf("accepted truncation at byte %d", n)
		}
	}
	for _, marker := range []byte{0xc2, 0xdd, 0xee} {
		p := bytes.Clone(data)
		i := bytes.Index(p, []byte{0xff, 0xc0})
		p[i+1] = marker
		if Decode(p, cfg) != nil {
			t.Fatalf("accepted marker %x", marker)
		}
	}
	cfg.Width++
	if Decode(data, cfg) != nil {
		t.Fatal("ignored dimensions used for limits")
	}
}

func FuzzProgressive(f *testing.F) {
	data, err := os.ReadFile("testdata/progressive.jpg")
	if err != nil {
		f.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(uint16(730), []byte{0x0})
	f.Add(uint16(2258), []byte{0xff, 0})
	f.Fuzz(func(t *testing.T, offset uint16, change []byte) {
		p := bytes.Clone(data)
		copy(p[int(offset)%len(p):], change)
		if img := Decode(p, cfg); img != nil {
			comparePlanes(t, p, img)
		}
	})
}

func FuzzBaseline(f *testing.F) {
	data, cfg := encode(f, image.NewRGBA(image.Rect(0, 0, 256, 256)), 85)
	// Mutate short spans of a full scan so most trials exercise a table
	// or block instead of stopping at the first signature byte.
	f.Add(uint16(615), []byte{0})
	f.Add(uint16(143), []byte{1, 0x22})
	f.Fuzz(func(t *testing.T, offset uint16, change []byte) {
		p := bytes.Clone(data)
		copy(p[int(offset)%len(p):], change)
		if img := Decode(p, cfg); img != nil {
			comparePlanes(t, p, img)
		}
	})
}
