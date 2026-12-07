package ico

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestInvalidDirectoryEntryFallsBack(t *testing.T) {
	good := iconEntry(1, 1, 24, dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, make([]byte, 4)))
	bad := iconEntry(2, 2, 32, []byte{40, 0, 0, 0})
	for _, tc := range []struct {
		name   string
		offset int
		value  uint32
	}{{"offset", 18, 0xffffffff}, {"overlap", 18, 6}, {"size", 14, 0xffffffff}, {"empty", 14, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			b := multiIcon(bad, good)
			binary.LittleEndian.PutUint32(b[tc.offset:], tc.value)
			assertIconPixel(t, b, color.NRGBA{R: 255, A: 255})
		})
	}
}

func TestRejectPartialANDMask(t *testing.T) {
	for n := 1; n < 4; n++ {
		b := iconEntry(1, 1, 32, dib(1, 1, 32, nil, []byte{12, 34, 56, 128}, make([]byte, n)))
		if _, err := (Decoder{}).Decode(b); err == nil {
			t.Fatalf("accepted %d-byte partial mask", n)
		}
	}
}

func TestRejectInvalidDIBAndFallback(t *testing.T) {
	good := iconEntry(1, 1, 24, dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, make([]byte, 4)))
	base := dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, make([]byte, 4))
	for _, tc := range []struct {
		name   string
		offset int
		value  uint32
	}{
		{"oversized header", 0, 0xffffffff}, {"unknown header", 0, 64},
		{"width mismatch", 4, 2}, {"negative width", 4, 0xffffffff}, {"huge width", 4, 0x7fffffff},
		{"height mismatch", 8, 4}, {"negative height", 8, 0xfffffffe}, {"huge height", 8, 0x7fffffff},
		{"invalid depth", 12, 1 | 2<<16}, {"invalid planes", 12, 2 | 24<<16},
		{"unknown compression", 16, 42}, {"huge palette", 32, 0xffffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := append([]byte(nil), base...)
			binary.LittleEndian.PutUint32(b[tc.offset:], tc.value)
			bad := iconEntry(1, 1, 32, b)
			if _, err := (Decoder{}).Decode(bad); err == nil {
				t.Fatal("accepted invalid ICO DIB")
			}
			assertIconPixel(t, multiIcon(bad, good), color.NRGBA{R: 255, A: 255})
		})
	}
	for _, masks := range [][]uint32{{0, 0x7e0, 0x1f}, {0xf800, 0x7e0, 0x3f}, {0xa800, 0x7e0, 0x1f}, {0x1f000, 0x7e0, 0x1f}} {
		bad := iconEntry(1, 1, 32, bitfieldDIB(40, 16, 3, masks, make([]byte, 4), make([]byte, 4)))
		if _, err := (Decoder{}).Decode(bad); err == nil {
			t.Fatal("accepted invalid masks")
		}
		assertIconPixel(t, multiIcon(bad, good), color.NRGBA{R: 255, A: 255})
	}
}

func TestICOTruncationAtEveryByte(t *testing.T) {
	b := iconEntry(1, 1, 24, dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, make([]byte, 4)))
	for n := 0; n < len(b); n++ {
		if _, err := (Decoder{}).Decode(b[:n]); err == nil {
			t.Fatalf("accepted %d/%d bytes", n, len(b))
		}
	}
	// Also shrink the directory's size to exercise DIB parsing itself.
	payload := bitfieldDIB(40, 16, 3, []uint32{0xf800, 0x7e0, 0x1f}, make([]byte, 4), make([]byte, 4))
	for n := 0; n < len(payload); n++ {
		if _, err := (Decoder{}).Decode(iconEntry(1, 1, 16, payload[:n])); err == nil {
			t.Fatalf("accepted %d/%d payload bytes", n, len(payload))
		}
	}
}

func TestPNGDimensionMismatchAndCorruptionFallback(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(0, 0, color.NRGBA{B: 255, A: 128})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	assertIconPixel(t, iconEntry(2, 2, 32, buf.Bytes()), color.NRGBA{B: 255, A: 128})
	good := iconEntry(1, 1, 24, dib(1, 1, 24, nil, []byte{0, 0, 255, 0}, make([]byte, 4)))
	for _, bad := range [][]byte{iconEntry(3, 3, 32, buf.Bytes()), iconEntry(2, 2, 32, buf.Bytes()[:buf.Len()-10])} {
		if _, err := (Decoder{}).Decode(bad); err == nil {
			t.Fatal("accepted invalid PNG")
		}
		assertIconPixel(t, multiIcon(bad, good), color.NRGBA{R: 255, A: 255})
	}
}

func TestICOZeroDirectoryDimensionsMean256(t *testing.T) {
	pixels := make([]byte, 256*256*4)
	// Top-left in bottom-up storage, with no AND mask.
	copy(pixels[255*256*4:], []byte{12, 34, 56, 128})
	b := iconEntry(256, 256, 32, dib(256, 256, 32, nil, pixels, nil))
	decoded, err := (Decoder{}).Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != image.Rect(0, 0, 256, 256) {
		t.Fatalf("bounds = %v", decoded.Bounds())
	}
	assertIconPixel(t, b, color.NRGBA{R: 56, G: 34, B: 12, A: 128})
}
