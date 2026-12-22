package cur

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/ico"
)

type cursorEntry struct {
	w, h, x, y int
	payload    []byte
}

func cursorFile(entries ...cursorEntry) []byte {
	data := make([]byte, 6+16*len(entries))
	data[2] = 2
	binary.LittleEndian.PutUint16(data[4:], uint16(len(entries)))
	for i, entry := range entries {
		item := data[6+16*i:]
		item[0], item[1] = byte(entry.w), byte(entry.h)
		binary.LittleEndian.PutUint16(item[4:], uint16(entry.x))
		binary.LittleEndian.PutUint16(item[6:], uint16(entry.y))
		binary.LittleEndian.PutUint32(item[8:], uint32(len(entry.payload)))
		binary.LittleEndian.PutUint32(item[12:], uint32(len(data)))
		data = append(data, entry.payload...)
	}
	return data
}

func pngCursor(t *testing.T, w, h, x, y int) cursorEntry {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.SetNRGBA(x, y, color.NRGBA{B: 183, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return cursorEntry{w, h, x, y, buf.Bytes()}
}

func TestPNGSelectionKeepsHotspotAndDirectoryOrder(t *testing.T) {
	data := cursorFile(pngCursor(t, 1, 1, 0, 0), pngCursor(t, 4, 3, 2, 1), pngCursor(t, 4, 3, 1, 2))
	decoded, err := picsetgo.DecodeBySignature(data)
	if err != nil || decoded == nil {
		t.Fatalf("DecodeBySignature = %v, %v", decoded, err)
	}
	if decoded.Format != "cur" || decoded.Meta["hotspotX"] != 2 || decoded.Meta["hotspotY"] != 1 || decoded.Meta["imageCount"] != 3 {
		t.Fatalf("format %s, metadata %v", decoded.Format, decoded.Meta)
	}
	if got := color.NRGBAModel.Convert(decoded.At(2, 1)); got != (color.NRGBA{B: 183, A: 255}) {
		t.Fatalf("pixel at hotspot = %v", got)
	}
	cfg, err := DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 4 || cfg.Height != 3 || cfg.ColorModel == nil {
		t.Fatalf("DecodeConfig = %v, %v", cfg, err)
	}
}

func TestDIBMaskAndFallback(t *testing.T) {
	// Two bottom-up BGR pixels with a DWORD-padded row and a transparent second pixel.
	dib := make([]byte, 40)
	dib[0], dib[4], dib[8], dib[12], dib[14] = 40, 2, 2, 1, 24
	dib = append(dib, 3, 5, 7, 11, 13, 17, 0, 0, 0x40, 0, 0, 0)
	data := cursorFile(cursorEntry{4, 4, 2, 3, []byte{12}}, cursorEntry{2, 1, 1, 0, dib})
	binary.LittleEndian.PutUint32(data[18:], 0xffffffff)
	if !(Decoder{}).MatchSignature(data) {
		t.Fatal("missed valid second entry")
	}
	img, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out := img.(*picsetgo.Image)
	if out.Meta["hotspotX"] != 1 || out.Meta["hotspotY"] != 0 || len(out.Warnings) == 0 {
		t.Fatalf("metadata %v, warnings %v", out.Meta, out.Warnings)
	}
	for x, want := range []color.NRGBA{{R: 7, G: 5, B: 3, A: 255}, {R: 17, G: 13, B: 11}} {
		if got := color.NRGBAModel.Convert(out.At(x, 0)); got != want {
			t.Fatalf("pixel %d = %v, want %v", x, got, want)
		}
	}
}

func TestRejectInvalidAndUnrelatedFiles(t *testing.T) {
	good := cursorFile(pngCursor(t, 3, 2, 2, 1))
	if _, err := (ico.Decoder{}).Decode(good); err == nil {
		t.Fatal("ICO decoder accepted CUR")
	}
	icon := append([]byte(nil), good...)
	icon[2] = 1
	// Type 2 TGA files begin with the same four bytes as CUR.
	tga := make([]byte, 18+12)
	tga[2], tga[12], tga[14], tga[16] = 2, 2, 2, 24
	for _, data := range [][]byte{nil, icon, tga} {
		if (Decoder{}).MatchSignature(data) {
			t.Fatalf("matched non-CUR input %x", data)
		}
		if _, err := Decode(bytes.NewReader(data)); err == nil {
			t.Fatal("accepted non-CUR input")
		}
		if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Fatal("accepted non-CUR config")
		}
	}
	for n := 0; n < len(good); n++ {
		if _, err := (Decoder{}).Decode(good[:n]); err == nil {
			t.Fatalf("accepted truncation at byte %d", n)
		}
	}
	good[10] = 3
	if _, err := (Decoder{}).Decode(good); err == nil {
		t.Fatal("accepted hotspot beyond image")
	}
}

func TestSignatureRequiresEmbeddedImage(t *testing.T) {
	// TGA ignores the color-map origin for truecolor images. Its dimensions,
	// depth and first pixel can all happen to describe an in-bounds CUR entry.
	const width, height = 192, 4096
	tga := make([]byte, 18+width*height*2)
	tga[2], tga[4], tga[16], tga[18] = 2, 1, 16, 22
	binary.LittleEndian.PutUint16(tga[12:14], width)
	binary.LittleEndian.PutUint16(tga[14:16], height)
	if (Decoder{}).MatchSignature(tga) {
		t.Fatal("matched a truecolor TGA with coincidental directory offsets")
	}
}

func TestDecodeConfigRequiresImageHeaderOnly(t *testing.T) {
	large := pngCursor(t, 3, 2, 1, 0)
	large.payload = large.payload[:len(large.payload)-12] // omit IEND
	data := cursorFile(large, pngCursor(t, 1, 1, 0, 0))
	cfg, err := DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 3 || cfg.Height != 2 {
		t.Fatalf("config = %v, %v", cfg, err)
	}
	out, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds() != image.Rect(0, 0, 1, 1) || len(out.Warnings) == 0 || out.Meta["hotspotX"] != 0 {
		t.Fatalf("fallback bounds %v, warnings %v, metadata %v", out.Bounds(), out.Warnings, out.Meta)
	}
}

func TestCollectionRenditions(t *testing.T) {
	b := cursorFile(pngCursor(t, 2, 2, 1, 0), pngCursor(t, 3, 3, 2, 1))
	for _, format := range []string{"cur", "ico"} {
		c, err := picsetgo.OpenCollectionBytes(b)
		if err != nil || c.Len() != 2 {
			t.Fatal(c, err)
		}
		i, _ := c.Info(1)
		img, err := c.Decode(0)
		if err != nil || img.Bounds().Dx() != 2 || i.Format != format || format == "cur" && i.HotspotX != 2 {
			t.Fatal(i, err)
		}
		c.Close()
		b[2] = 1
	}
}
