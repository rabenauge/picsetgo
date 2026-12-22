package tim

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func words(values ...uint16) []byte {
	data := make([]byte, 2*len(values))
	for i, v := range values {
		binary.LittleEndian.PutUint16(data[2*i:], v)
	}
	return data
}

func block(x, y, w, h uint16, payload []byte) []byte {
	data := make([]byte, 12)
	binary.LittleEndian.PutUint32(data, uint32(12+len(payload)))
	copy(data[4:], words(x, y, w, h))
	return append(data, payload...)
}

func file(flags uint32, blocks ...[]byte) []byte {
	data := make([]byte, 8)
	data[0] = 0x10
	binary.LittleEndian.PutUint32(data[4:], flags)
	for _, b := range blocks {
		data = append(data, b...)
	}
	return data
}

func assertPixels(t *testing.T, data []byte, width, height int, want []color.NRGBA) {
	t.Helper()
	before := bytes.Clone(data)
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "tim" || decoded.Bounds() != image.Rect(0, 0, width, height) {
		t.Fatalf("format=%s bounds=%v", decoded.Format, decoded.Bounds())
	}
	if decoded.Meta["width"] != width || decoded.Meta["height"] != height {
		t.Fatalf("metadata=%v", decoded.Meta)
	}
	for i, expected := range want {
		got := color.NRGBAModel.Convert(decoded.Image.At(i%width, i/width)).(color.NRGBA)
		if got != expected {
			t.Fatalf("pixel(%d,%d)=%v, want %v", i%width, i/width, got, expected)
		}
	}
	if !bytes.Equal(data, before) {
		t.Fatal("Decode modified input")
	}
}

func TestDecodeIndexedModes(t *testing.T) {
	for _, mode := range []uint32{0, 1} {
		t.Run(string(rune('0'+mode)), func(t *testing.T) {
			paletteSize := 16
			width := 4
			pixels := []byte{0x21, 0x03, 0x30, 0x12}
			if mode == 1 {
				paletteSize, width = 256, 2
				pixels = []byte{1, 255, 0, 2}
			}
			palette := make([]uint16, paletteSize)
			palette[1], palette[2], palette[3] = 0x001f, 0x03e0, 0x7c00
			palette[paletteSize-1] = 0x7fff
			data := file(mode|8, block(16, 480, uint16(paletteSize), 1, words(palette...)), block(640, 256, 1, 2, pixels))
			red, green, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 255}, color.NRGBA{B: 255, A: 255}
			want := []color.NRGBA{red, green, blue, {}, {}, blue, green, red}
			if mode == 1 {
				want = []color.NRGBA{red, {R: 255, G: 255, B: 255, A: 255}, {}, green}
			}
			assertPixels(t, data, width, 2, want)
			decoded, _ := (Decoder{}).Decode(data)
			if decoded.Meta["bitDepth"] != 4+int(mode)*4 || decoded.Meta["vramX"] != 640 || decoded.Meta["vramY"] != 256 || decoded.Meta["clutX"] != 16 || decoded.Meta["clutY"] != 480 {
				t.Fatalf("metadata=%v", decoded.Meta)
			}
		})
	}
}

func TestDecode16BitColorsAndTransparency(t *testing.T) {
	data := file(2, block(0, 0, 4, 2, words(0, 0x8000, 0x001f, 0x83e0, 0x7c00, 0x7fff, 0x4210, 0x0443)))
	assertPixels(t, data, 4, 2, []color.NRGBA{
		{}, {A: 255}, {R: 255, A: 255}, {G: 255, A: 255},
		{B: 255, A: 255}, {R: 255, G: 255, B: 255, A: 255},
		{R: 132, G: 132, B: 132, A: 255}, {R: 24, G: 16, B: 8, A: 255},
	})
	decoded, _ := (Decoder{}).Decode(data)
	r := decoded.ImportReport(data)
	if len(r.Findings) != 1 || r.Findings[0].Code != "opaque_stp" {
		t.Fatal(r)
	}
	if decoded.Meta["bitDepth"] != 16 || decoded.Meta["semiTransparentPixels"] != 1 || !strings.Contains(strings.Join(decoded.Warnings, " "), "STP") {
		t.Fatalf("metadata=%v warnings=%v", decoded.Meta, decoded.Warnings)
	}
}

func TestIndexedTransparencyIsDeterminedByColor(t *testing.T) {
	for _, mode := range []uint32{0, 1} {
		entries := 16
		width := 4
		pixels := []byte{0x10, 0xf2}
		if mode == 1 {
			entries, width = 256, 4
			pixels = []byte{0, 1, 2, 255}
		}
		palette := make([]uint16, entries)
		palette[0], palette[2], palette[entries-1] = 0x001f, 0x8000, 0xfc00
		wordWidth := uint16(len(pixels) / 2)
		data := file(mode|8, block(0, 0, uint16(entries), 1, words(palette...)), block(0, 0, wordWidth, 1, pixels))
		assertPixels(t, data, width, 1, []color.NRGBA{{R: 255, A: 255}, {}, {A: 255}, {B: 255, A: 255}})
		decoded, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if decoded.Meta["semiTransparentPixels"] != 1 || !strings.Contains(strings.Join(decoded.Warnings, " "), "STP") {
			t.Fatalf("metadata=%v warnings=%v", decoded.Meta, decoded.Warnings)
		}
	}
}

func TestDecode24BitRGBRowPadding(t *testing.T) {
	for _, tc := range []struct {
		name   string
		w      uint16
		width  int
		pixels []byte
		want   []color.NRGBA
	}{
		{"packed", 3, 2, []byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0}, []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}, {A: 255}}},
		{"one padding byte", 2, 1, []byte{1, 2, 3, 255, 4, 5, 6, 254}, []color.NRGBA{{R: 1, G: 2, B: 3, A: 255}, {R: 4, G: 5, B: 6, A: 255}}},
		{"two padding bytes", 4, 2, []byte{1, 2, 3, 4, 5, 6, 254, 255, 7, 8, 9, 10, 11, 12, 253, 252}, []color.NRGBA{{R: 1, G: 2, B: 3, A: 255}, {R: 4, G: 5, B: 6, A: 255}, {R: 7, G: 8, B: 9, A: 255}, {R: 10, G: 11, B: 12, A: 255}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := file(3, block(10, 20, tc.w, 2, tc.pixels))
			assertPixels(t, data, tc.width, 2, tc.want)
			decoded, _ := (Decoder{}).Decode(data)
			if decoded.Meta["bitDepth"] != 24 || len(decoded.Warnings) != 0 {
				t.Fatalf("metadata=%v warnings=%v", decoded.Meta, decoded.Warnings)
			}
		})
	}
}

func TestFirstPaletteInHorizontalAndVerticalCLUTs(t *testing.T) {
	for _, tc := range []struct{ w, h uint16 }{{32, 1}, {16, 2}, {32, 2}} {
		palette := make([]uint16, int(tc.w)*int(tc.h))
		palette[1], palette[17] = 0x001f, 0x03e0
		data := file(8, block(0, 0, tc.w, tc.h, words(palette...)), block(0, 0, 1, 1, []byte{0x11, 0x11}))
		red := color.NRGBA{R: 255, A: 255}
		assertPixels(t, data, 4, 1, []color.NRGBA{red, red, red, red})
		decoded, _ := (Decoder{}).Decode(data)
		if decoded.Meta["paletteCount"] != len(palette)/16 || decoded.Meta["selectedPalette"] != 0 || !strings.Contains(strings.Join(decoded.Warnings, " "), "first palette") {
			t.Fatalf("metadata=%v warnings=%v", decoded.Meta, decoded.Warnings)
		}
	}
}

func TestCompatibilityHandling(t *testing.T) {
	data := file(0xc0aed992, block(10, 20, 1, 1, words(0x001f, 0))) // padded odd-word block
	data = append(data, 0xaa, 0xbb)
	assertPixels(t, data, 1, 1, []color.NRGBA{{R: 255, A: 255}})
	decoded, _ := (Decoder{}).Decode(data)
	warnings := strings.Join(decoded.Warnings, " ")
	if decoded.Meta["flags"] != uint32(0xc0aed992) || !strings.Contains(warnings, "reserved") || !strings.Contains(warnings, "trailing") {
		t.Fatalf("metadata=%v warnings=%v", decoded.Meta, decoded.Warnings)
	}
	// A direct-color file may contain a CLUT block that is irrelevant to its pixels.
	assertPixels(t, file(10, block(0, 0, 1, 1, words(0)), block(0, 0, 1, 1, words(0x001f))), 1, 1, []color.NRGBA{{R: 255, A: 255}})
}

func TestDecodeRejectsMalformedInputs(t *testing.T) {
	valid := file(2, block(0, 0, 2, 1, words(0x001f, 0x03e0)))
	mutate := func(offset int, value uint32) []byte {
		data := bytes.Clone(valid)
		binary.LittleEndian.PutUint32(data[offset:], value)
		return data
	}
	for _, tc := range []struct {
		name    string
		data    []byte
		message string
	}{
		{"wrong magic", mutate(0, 0x20), "not a TIM"},
		{"compressed header", mutate(0, 0x10010), "compressed"},
		{"version", mutate(0, 0x110), "version"},
		{"mixed mode", mutate(4, 4), "mode"},
		{"unsupported mode", mutate(4, 7), "mode"},
		{"no 4-bit palette", mutate(4, 0), "CLUT"},
		{"no 8-bit palette", mutate(4, 1), "CLUT"},
		{"block size below header", mutate(8, 11), "block size"},
		{"block size beyond file", mutate(8, 0xffffffff), "truncated"},
		{"payload below dimensions", mutate(8, 14), "block size"},
		{"zero width", mutate(16, 1<<16), "dimensions"},
		{"zero height", mutate(16, 2), "dimensions"},
		{"oversized dimensions", mutate(16, 0xffffffff), "dimensions"},
		{"pixel limit", mutate(16, 5001<<16|20000), "limit"},
		{"24-bit zero pixels", file(3, block(0, 0, 1, 1, words(0))), "dimensions"},
		{"short 4-bit palette", file(8, block(0, 0, 15, 1, make([]byte, 30)), block(0, 0, 1, 1, words(0))), "CLUT"},
		{"short 8-bit palette", file(9, block(0, 0, 16, 1, make([]byte, 32)), block(0, 0, 1, 1, words(0))), "CLUT"},
		{"incomplete palettes", file(8, block(0, 0, 17, 1, make([]byte, 34)), block(0, 0, 1, 1, words(0))), "CLUT"},
		{"extra block bytes", file(2, block(0, 0, 2, 1, words(0, 0, 0))), "block size"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decoded, err := (Decoder{}).Decode(tc.data)
			if decoded != nil || err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("Decode=(%v,%v), want error containing %q", decoded, err, tc.message)
			}
		})
	}
}

func TestEveryTruncatedPrefix(t *testing.T) {
	palette := make([]uint16, 256)
	for _, data := range [][]byte{
		file(2, block(0, 0, 2, 1, words(0x001f, 0x03e0))),
		file(9, block(0, 0, 256, 1, words(palette...)), block(0, 0, 1, 1, []byte{0, 255})),
	} {
		for n := 0; n < len(data); n++ {
			if decoded, err := (Decoder{}).Decode(data[:n]); decoded != nil || err == nil {
				t.Fatalf("prefix %d/%d decoded: %v,%v", n, len(data), decoded, err)
			}
		}
	}
}

func TestMatchAndFormatInfo(t *testing.T) {
	d := Decoder{}
	for _, data := range [][]byte{nil, {0x10}, {0x10, 0, 0}, {0x20, 0, 0, 0}, {0x10, 1, 0, 0}, {0x10, 0, 1, 0}, {0x10, 0, 2, 0}} {
		if d.Match(data) || d.MatchSignature(data) {
			t.Fatalf("matched non-TIM %x", data)
		}
	}
	for _, data := range [][]byte{{0x10, 0, 0, 0}} {
		if !d.Match(data) || !d.MatchSignature(data) {
			t.Fatalf("did not recognize TIM %x", data)
		}
	}
	info := d.FormatInfo()
	if d.Format() != "tim" || info.Format != "tim" || info.Description == "" || len(info.Extensions) != 1 || info.Extensions[0] != ".tim" {
		t.Fatalf("metadata=%+v", info)
	}
}

func TestProvidedSamples(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		height, bitDepth, transparent int
		first, last                   color.NRGBA
	}{
		{"bob1.tim", 256, 8, 12658, color.NRGBA{}, color.NRGBA{}},
		{"bob2.tim", 128, 8, 0, color.NRGBA{R: 74, G: 74, B: 57, A: 255}, color.NRGBA{R: 57, G: 57, B: 49, A: 255}},
		{"bob3.tim", 256, 8, 23673, color.NRGBA{}, color.NRGBA{}},
		{"bob4.tim", 256, 8, 37211, color.NRGBA{R: 33, G: 33, B: 33, A: 255}, color.NRGBA{}},
		{"bob5.tim", 256, 8, 38870, color.NRGBA{}, color.NRGBA{}},
		{"run.tim", 256, 16, 27635, color.NRGBA{}, color.NRGBA{}},
		{"texture.tim", 256, 8, 0, color.NRGBA{R: 115, G: 115, B: 115, A: 255}, color.NRGBA{R: 132, G: 132, B: 132, A: 255}},
		{"texture16.tim", 256, 16, 0, color.NRGBA{R: 115, G: 115, B: 115, A: 255}, color.NRGBA{R: 132, G: 132, B: 132, A: 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "testimgs", "tim", tc.name))
			if err != nil {
				t.Fatal(err)
			}
			before := bytes.Clone(data)
			decoded, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Bounds() != image.Rect(0, 0, 256, tc.height) || decoded.Meta["bitDepth"] != tc.bitDepth {
				t.Fatalf("bounds=%v metadata=%v", decoded.Bounds(), decoded.Meta)
			}
			img := decoded.Image.(*image.NRGBA)
			if img.NRGBAAt(0, 0) != tc.first || img.NRGBAAt(255, tc.height-1) != tc.last {
				t.Fatal("unexpected corner pixels")
			}
			transparent := 0
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] == 0 {
					transparent++
				}
			}
			if transparent != tc.transparent {
				t.Fatalf("transparent=%d, want %d", transparent, tc.transparent)
			}
			if !strings.Contains(strings.Join(decoded.Warnings, " "), "reserved") {
				t.Fatalf("warnings=%v", decoded.Warnings)
			}
			if !bytes.Equal(data, before) {
				t.Fatal("Decode modified sample")
			}
		})
	}
}

func BenchmarkDecodeTIM(b *testing.B) {
	for _, name := range []string{"texture.tim", "texture16.tim"} {
		b.Run(name, func(b *testing.B) {
			data, err := os.ReadFile(filepath.Join("..", "..", "testimgs", "tim", name))
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := picsetgo.Decode(data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
