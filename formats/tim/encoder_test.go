package tim

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestExportDefaultRGB555(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-2, 3, 2, 4))
	for i, c := range []color.NRGBA{{R: 255}, {A: 255}, {R: 255, A: 255}, {B: 255, A: 255}} {
		src.SetNRGBA(i-2, 3, c)
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, "tim", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := file(2, block(0, 0, 4, 1, words(0, 0x8000, 0x001f, 0x7c00)))
	if !bytes.Equal(data, want) {
		t.Fatalf("got %x, want %x", data, want)
	}
}

func TestExportIndexedLayout(t *testing.T) {
	src := image.NewNRGBA(image.Rect(5, -2, 9, 0))
	colors := []color.NRGBA{{}, {A: 255}, {R: 255, A: 128}, {B: 255, A: 255}}
	for x, c := range colors {
		src.SetNRGBA(5+x, -2, c)
		src.SetNRGBA(8-x, -1, c)
	}
	for _, tc := range []struct {
		depth  int
		flags  uint32
		width  uint16
		pixels []byte
	}{
		{4, 8, 1, []byte{0x10, 0x32, 0x23, 0x01}},
		{8, 9, 2, []byte{0, 1, 2, 3, 3, 2, 1, 0}},
	} {
		palette := make([]byte, 2<<tc.depth)
		copy(palette, words(0, 0x8000, 0x001f, 0x7c00))
		want := file(tc.flags, block(0, 2, 1<<tc.depth, 1, palette), block(0, 0, tc.width, 2, tc.pixels))
		var buf bytes.Buffer
		if err := Encode(&buf, src, &EncodeOptions{BitDepth: tc.depth}); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(buf.Bytes(), want) {
			t.Errorf("%d-bit output %x, want %x", tc.depth, buf.Bytes(), want)
		}
	}
}

func TestExportRGB24OddWidth(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-1, -1, 0, 1))
	src.SetNRGBA(-1, -1, color.NRGBA{R: 19, G: 87, B: 203, A: 255})
	src.SetNRGBA(-1, 0, color.NRGBA{R: 255, A: 128})
	var buf bytes.Buffer
	if err := Encode(&buf, src, &EncodeOptions{BitDepth: 24}); err != nil {
		t.Fatal(err)
	}
	want := file(3, block(0, 0, 2, 2, []byte{19, 87, 203, 0, 255, 127, 127, 0}))
	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("24-bit output %x, want %x", buf.Bytes(), want)
	}
}

func TestExportReducedPalettesKeepTransparency(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for i := 1; i < 512; i++ {
		src.SetNRGBA(i%32, i/32, color.NRGBA{R: uint8(i%32) << 3, G: uint8(i/32) << 3, B: 128, A: 255})
	}
	for _, depth := range []int{4, 8} {
		var first, repeat bytes.Buffer
		for _, dst := range []*bytes.Buffer{&first, &repeat} {
			if err := Encode(dst, src, &EncodeOptions{BitDepth: depth}); err != nil {
				t.Fatal(err)
			}
		}
		if !bytes.Equal(first.Bytes(), repeat.Bytes()) {
			t.Fatal("unstable palette")
		}
		got, err := (Decoder{}).Decode(first.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if got.Meta["bitDepth"] != depth || got.Bounds() != src.Bounds() || got.At(0, 0) != (color.NRGBA{}) {
			t.Fatalf("depth=%d metadata=%v first=%v", depth, got.Meta, got.At(0, 0))
		}
		used := make(map[color.Color]bool)
		for i := 1; i < 512; i++ {
			c := got.At(i%32, i/32).(color.NRGBA)
			if c.A != 255 || c.B != 132 {
				t.Fatalf("depth=%d pixel %d = %v", depth, i, c)
			}
			used[c] = true
		}
		if len(used) < 2 || len(used) >= 1<<depth {
			t.Fatalf("depth=%d opaque colors=%d", depth, len(used))
		}
	}
}

func TestExportRejectsInvalidGeometryAndOptions(t *testing.T) {
	for _, tc := range []struct{ w, h, depth int }{
		{3, 1, 4}, {3, 1, 8}, {43691, 1, 24}, {1, 65536, 16}, {0, 1, 16},
	} {
		src := image.NewGray(image.Rect(0, 0, tc.w, tc.h))
		var buf bytes.Buffer
		if err := Encode(&buf, src, &EncodeOptions{BitDepth: tc.depth}); err == nil || buf.Len() != 0 {
			t.Errorf("%+v: err=%v bytes=%d", tc, err, buf.Len())
		}
	}
	src := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	for _, opts := range []any{"16", &EncodeOptions{BitDepth: 32}} {
		if _, err := picsetgo.EncodeBytes(src, "tim", &picsetgo.EncodeOptions{FormatOptions: opts}); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
			t.Errorf("options %v: %v", opts, err)
		}
	}
}

func TestExportFitsVRAM(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 258, 512))
	var buf bytes.Buffer
	if err := Encode(&buf, src, &EncodeOptions{BitDepth: 8}); err != nil {
		t.Fatal(err)
	}
	got, err := (Decoder{}).Decode(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	// 258 pixels consume 129 words. The next CLUT boundary is word 144.
	if got.Meta["clutX"] != 144 || got.Meta["clutY"] != 0 {
		t.Fatalf("CLUT outside available VRAM: %v", got.Meta)
	}
	for _, tc := range []struct{ w, h, depth int }{{1, 513, 16}, {1025, 1, 16}, {683, 1, 24}, {1538, 512, 8}} {
		src := image.NewGray(image.Rect(0, 0, tc.w, tc.h))
		buf.Reset()
		if err := Encode(&buf, src, &EncodeOptions{BitDepth: tc.depth}); err == nil || buf.Len() != 0 {
			t.Errorf("%+v: err=%v, wrote %d bytes", tc, err, buf.Len())
		}
	}
}

func TestDirectEncoderRejectsNilImagePointer(t *testing.T) {
	var src *image.NRGBA
	var buf bytes.Buffer
	if err := (Encoder{}).Encode(&buf, &picsetgo.Image{Image: src}, nil); err == nil {
		t.Fatal("accepted nil image")
	}
}
