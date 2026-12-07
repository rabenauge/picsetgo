package amigaicon

import (
	"encoding/binary"
	"image/color"
	"strings"
	"testing"
)

func glowChunk(tag string, payload []byte) []byte {
	b := make([]byte, 8)
	copy(b, tag)
	binary.BigEndian.PutUint32(b[4:], uint32(len(payload)))
	b = append(b, payload...)
	if len(payload)&1 != 0 {
		b = append(b, 0)
	}
	return b
}

func glowForm(chunks ...[]byte) []byte {
	body := []byte("ICON")
	for _, chunk := range chunks {
		body = append(body, chunk...)
	}
	b := make([]byte, 8)
	copy(b, "FORM")
	binary.BigEndian.PutUint32(b[4:], uint32(len(body)))
	return append(b, body...)
}

func glowIMAG(transparent, colors, flags, imageCompression, paletteCompression, depth byte, pixels, palette []byte) []byte {
	b := []byte{transparent, colors - 1, flags, imageCompression, paletteCompression, depth, 0, 0, 0, 0}
	binary.BigEndian.PutUint16(b[6:], uint16(len(pixels)-1))
	if len(palette) > 0 {
		binary.BigEndian.PutUint16(b[8:], uint16(len(palette)-1))
	}
	b = append(b, pixels...)
	b = append(b, palette...)
	return glowChunk("IMAG", b)
}

func TestGlowIconRawPixelsPrivatePaletteAndAlpha(t *testing.T) {
	data := glowForm(glowChunk("FACE", []byte{1, 1, 0, 0x11, 0, 11}), glowIMAG(2, 4, 3, 0, 0, 2, []byte{0, 1, 2, 3}, []byte{200, 50, 100, 25, 75, 225, 1, 2, 3, 250, 180, 20}))
	img, err := decodeGlowIcon(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["variant"] != "glowicon" || img.Bounds().Dx() != 2 || img.Bounds().Dy() != 2 || len(img.Frames) != 0 {
		t.Fatalf("image=%+v", img)
	}
	want := []color.NRGBA{{200, 50, 100, 255}, {25, 75, 225, 255}, {1, 2, 3, 0}, {250, 180, 20, 255}}
	for i, pixel := range want {
		if got := color.NRGBAModel.Convert(img.At(i%2, i/2)); got != pixel {
			t.Fatalf("pixel %d=%v, want %v", i, got, pixel)
		}
	}
}

func TestGlowIconBitOrientedPackBitsAndCompressedPalette(t *testing.T) {
	// 4 literal 2-bit indices 0,1,2,3; repeat index2 twice. The repeat sample
	// ends in the middle of a byte, followed by zero padding.
	pixels := []byte{3, 0x1b, 0xff, 0x80}
	// Palette: three zero components, literal RGB triple, six repeated 255s.
	palette := []byte{0xfe, 0, 2, 20, 40, 60, 0xfb, 255}
	data := glowForm(glowChunk("FACE", []byte{2, 1, 0, 0, 0, 11}), glowIMAG(0, 4, 2, 1, 1, 2, pixels, palette))
	img, err := decodeGlowIcon(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []color.NRGBA{{0, 0, 0, 255}, {20, 40, 60, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}, {255, 255, 255, 255}}
	for i, pixel := range want {
		if got := color.NRGBAModel.Convert(img.At(i%3, i/3)); got != pixel {
			t.Fatalf("pixel %d=%v, want %v", i, got, pixel)
		}
	}
}

func TestGlowIconSelectedPaletteInheritanceIsNotAnimation(t *testing.T) {
	face := glowChunk("FACE", []byte{1, 0, 0, 0, 0, 5})
	normal := glowIMAG(0, 2, 3, 0, 0, 1, []byte{0, 1}, []byte{10, 20, 30, 200, 100, 50})
	selected := glowIMAG(1, 2, 1, 0, 0, 1, []byte{1, 0}, nil)
	img, err := decodeGlowIcon(glowForm(face, normal, selected))
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["imageCount"] != 2 || img.Meta["selectedImage"] != false || len(img.Frames) != 0 {
		t.Fatalf("image=%+v", img)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{10, 20, 30, 0}) {
		t.Fatalf("normal pixel=%v", got)
	}
	// Invalid normal index, but its palette remains usable for selected state.
	badNormal := glowIMAG(0, 2, 3, 0, 0, 1, []byte{3, 1}, []byte{10, 20, 30, 200, 100, 50})
	img, err = decodeGlowIcon(glowForm(face, badNormal, selected))
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["selectedImage"] != true || len(img.Warnings) == 0 {
		t.Fatalf("image=%+v", img)
	}
	for x, want := range []color.NRGBA{{200, 100, 50, 0}, {10, 20, 30, 255}} {
		if got := color.NRGBAModel.Convert(img.At(x, 0)); got != want {
			t.Fatalf("selected pixel%d=%v, want %v", x, got, want)
		}
	}
}

func TestGlowIconRejectsMalformedData(t *testing.T) {
	face := glowChunk("FACE", []byte{1, 0, 0, 0, 0, 5})
	good := glowIMAG(0, 2, 2, 0, 0, 1, []byte{0, 1}, []byte{10, 20, 30, 200, 100, 50})
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"no FACE", glowForm(good)},
		{"short FACE", glowForm(glowChunk("FACE", []byte{1, 0}), good)},
		{"no image", glowForm(face)},
		{"short IMAG", glowForm(face, glowChunk("IMAG", []byte{0, 1, 2}))},
		{"missing palette", glowForm(face, glowIMAG(0, 2, 0, 0, 0, 1, []byte{0, 1}, nil))},
		{"palette index", glowForm(face, glowIMAG(0, 2, 2, 0, 0, 1, []byte{0, 2}, []byte{1, 2, 3, 4, 5, 6}))},
		{"transparent index", glowForm(face, glowIMAG(3, 2, 3, 0, 0, 1, []byte{0, 1}, []byte{1, 2, 3, 4, 5, 6}))},
		{"image compression", glowForm(face, glowIMAG(0, 2, 2, 2, 0, 1, []byte{0, 1}, []byte{1, 2, 3, 4, 5, 6}))},
		{"palette compression", glowForm(face, glowIMAG(0, 2, 2, 0, 2, 1, []byte{0, 1}, []byte{1, 2, 3, 4, 5, 6}))},
		{"depth zero", glowForm(face, glowIMAG(0, 2, 2, 0, 0, 0, []byte{0, 1}, []byte{1, 2, 3, 4, 5, 6}))},
		{"depth nine", glowForm(face, glowIMAG(0, 2, 2, 0, 0, 9, []byte{0, 1}, []byte{1, 2, 3, 4, 5, 6}))},
		{"run overflow", glowForm(face, glowIMAG(0, 2, 2, 1, 0, 1, []byte{0x81, 0x80}, []byte{1, 2, 3, 4, 5, 6}))},
		{"truncated literal", glowForm(face, glowIMAG(0, 2, 2, 1, 0, 8, []byte{1, 0}, []byte{1, 2, 3, 4, 5, 6}))},
		{"truncated repeat", glowForm(face, glowIMAG(0, 2, 2, 1, 0, 1, []byte{255}, []byte{1, 2, 3, 4, 5, 6}))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if img, err := decodeGlowIcon(tc.data); err == nil || img != nil {
				t.Fatalf("image=%v error=%v", img, err)
			}
		})
	}
	data := glowForm(face, good)
	for end := 0; end < len(data); end++ {
		if img, err := decodeGlowIcon(data[:end]); err == nil || img != nil {
			t.Fatalf("prefix%d: image=%v error=%v", end, img, err)
		}
	}
	// Host-size conversion of hostile IFF sizes must not wrap.
	binary.BigEndian.PutUint32(data[4:], 0xffffffff)
	if _, err := decodeGlowIcon(data); err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("huge FORM: %v", err)
	}
}

func TestGlowIconPackBitsNoOpsAndUnusedPadding(t *testing.T) {
	for _, pixels := range [][]byte{
		{0, 0x7f},             // one literal zero bit, followed by seven unused set bits
		{0x80, 0, 0x40, 0x7f}, // no-op, one zero, trailing no-op, seven set pad bits
	} {
		data := glowForm(glowChunk("FACE", []byte{0, 0, 0, 0, 0, 2}), glowIMAG(0, 1, 2, 1, 0, 1, pixels, []byte{20, 40, 60}))
		img, err := decodeGlowIcon(data)
		if err != nil {
			t.Fatalf("pixels=%x: %v", pixels, err)
		}
		if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{20, 40, 60, 255}) {
			t.Fatalf("pixel=%v", got)
		}
	}
}

func TestGlowIconCompressedDepthsAnd256Colors(t *testing.T) {
	palette := make([]byte, 256*3)
	for i := 0; i < 256; i++ {
		palette[i*3], palette[i*3+1], palette[i*3+2] = byte(i), byte(i), byte(i)
	}
	for depth := 1; depth <= 8; depth++ {
		index := (1 << depth) - 1
		pixels := []byte{0, byte(index << (8 - depth))}
		// A zero colors byte encodes 256-1 through the builder's byte wrap.
		data := glowForm(glowChunk("FACE", []byte{0, 0, 0, 0, 2, 0xff}), glowIMAG(0, 0, 2, 1, 0, byte(depth), pixels, palette))
		img, err := decodeGlowIcon(data)
		if err != nil {
			t.Fatalf("depth%d: %v", depth, err)
		}
		want := color.NRGBA{byte(index), byte(index), byte(index), 255}
		if got := color.NRGBAModel.Convert(img.At(0, 0)); got != want {
			t.Fatalf("depth%d: pixel=%v want %v", depth, got, want)
		}
	}
}
