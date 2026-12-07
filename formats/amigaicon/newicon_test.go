package amigaicon

import (
	"image/color"
	"testing"
)

func TestNewIconLiteralPaletteAndPixels(t *testing.T) {
	// RGB bytes are 000000 ff0000 00ff00, packed MSB-first in seven-bit
	// groups. Pixel indices 0,1,2 occupy 00 01 10 plus one zero pad bit.
	for _, transparency := range []byte{'B', 'C'} {
		lines := [][]byte{
			append([]byte{transparency, '$', '"', '!', '$'}, []byte("   /\xc9   \xd0` ")...),
			[]byte(","),
		}
		img, err := decodeNewIcon(lines)
		if err != nil {
			t.Fatal(err)
		}
		alpha := uint8(255)
		if transparency == 'B' {
			alpha = 0
		}
		want := []color.NRGBA{{0, 0, 0, alpha}, {255, 0, 0, 255}, {0, 255, 0, 255}}
		if img.Bounds().Dx() != 3 || img.Bounds().Dy() != 1 {
			t.Fatalf("bounds = %v, want 3x1", img.Bounds())
		}
		for x, c := range want {
			if got := img.NRGBAAt(x, 0); got != c {
				t.Errorf("%c pixel %d = %v, want %v", transparency, x, got, c)
			}
		}
	}
}

func TestNewIconEncodingRangeBoundaries(t *testing.T) {
	// Encoded 6F A1 D0 20 maps to seven-bit 79,80,127,0: the
	// first 24 bits are RGB 9F43F8, followed by four zero pad bits.
	img, err := decodeNewIcon([][]byte{[]byte("C\"\"!\"\x6f\xa1\xd0\x20"), {0x20}})
	if err != nil {
		t.Fatal(err)
	}
	if got := img.NRGBAAt(0, 0); got != (color.NRGBA{159, 67, 248, 255}) {
		t.Fatalf("pixel = %v, want RGB 9F43F8", got)
	}
}

func TestNewIconResetsPaletteAndRasterAtLineBoundaries(t *testing.T) {
	// Each RGB triplet is padded separately (24 bits -> 28 bits).
	// Each raster line stores three 2-bit pixels and one pad bit.
	lines := [][]byte{
		[]byte("C'\"!$    "),
		[]byte("\xd0`  "),
		[]byte(" _\xb1 "),
		[]byte(","),
		[]byte("h"),
	}
	img, err := decodeNewIcon(lines)
	if err != nil {
		t.Fatal(err)
	}
	want := []color.NRGBA{{0, 0, 0, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {0, 255, 0, 255}, {255, 0, 0, 255}, {0, 0, 0, 255}}
	for x, c := range want {
		if got := img.NRGBAAt(x, 0); got != c {
			t.Errorf("pixel %d = %v, want %v", x, got, c)
		}
	}
}

func TestNewIconZeroRuns(t *testing.T) {
	// D4 = four seven-bit zero groups: a black palette entry plus 4 pad bits.
	// D2 = fourteen zero bits: eight 1-bit pixels plus 6 pad bits.
	img, err := decodeNewIcon([][]byte{[]byte("C)\"!\"\xd4"), {0xd2}})
	if err != nil {
		t.Fatal(err)
	}
	if got := img.NRGBAAt(7, 0); got != (color.NRGBA{0, 0, 0, 255}) {
		t.Fatalf("last pixel = %v", got)
	}
}

func TestNewIconDiscardsResidualBitsAtLineBoundaries(t *testing.T) {
	// The first palette line ends with four one bits; the first raster line
	// ends with one one bit. Neither residual belongs to the following line.
	lines := [][]byte{
		[]byte("C'\"!$   /"),
		[]byte("\xd0`  "),
		[]byte(" _\xb1 "),
		[]byte("-"),
		[]byte("i"),
	}
	img, err := decodeNewIcon(lines)
	if err != nil {
		t.Fatal(err)
	}
	want := []color.NRGBA{{0, 0, 0, 255}, {255, 0, 0, 255}, {0, 255, 0, 255}, {0, 255, 0, 255}, {255, 0, 0, 255}, {0, 0, 0, 255}}
	for x, c := range want {
		if got := img.NRGBAAt(x, 0); got != c {
			t.Errorf("pixel %d = %v, want %v", x, got, c)
		}
	}
}

func TestNewIconDiscardsSurplusInFinalPaletteAndRasterLines(t *testing.T) {
	tests := []struct {
		name            string
		palette, raster string
	}{
		{"nonzero residual bits", "   /", "!"},
		{"palette surplus groups", "    \xd0\xff", " "},
		{"raster surplus groups", "    ", " \xd0\xff"},
		{"palette run extends past required samples", "\xff", " "},
		{"raster run extends past required samples", "\xd4", "\xff"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, err := decodeNewIcon([][]byte{[]byte("C\"\"!\"" + tt.palette), []byte(tt.raster)})
			if err != nil {
				t.Fatal(err)
			}
			if got := img.NRGBAAt(0, 0); got != (color.NRGBA{0, 0, 0, 255}) {
				t.Fatalf("pixel = %v, want opaque black", got)
			}
		})
	}
}

func TestNewIconNineBitPalette(t *testing.T) {
	// Header %\" = 4*64+1 = 257 colors. The last entry is red, and the
	// raster 100000000 = 256 selects it rather than truncating to byte zero.
	palette := make([]uint16, 257*3)
	palette[256*3] = 255
	lines := [][]byte{[]byte("C\"\"%\"")}
	for len(palette) > 0 {
		n := min(105, len(palette)) // 105 bytes -> 120 encoded characters.
		lines = append(lines, newIconTestPack(palette[:n], 8))
		palette = palette[n:]
	}
	lines = append(lines, []byte("` "))
	img, err := decodeNewIcon(lines)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.NRGBAAt(0, 0); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("pixel = %v, want red", got)
	}
}

func TestNewIconRejectsMalformedData(t *testing.T) {
	validHeader := "C\"\"!\""
	tests := []struct {
		name  string
		lines [][]byte
	}{
		{"empty", nil},
		{"short header", [][]byte{[]byte("C\"\"")}},
		{"unknown transparency", [][]byte{[]byte("A\"\"!\"\xd4"), {0x20}}},
		{"zero width", [][]byte{[]byte("C!\"!\"\xd4"), {0x20}}},
		{"oversized dimensions", [][]byte{[]byte("C\x7f\"!\"\xd4"), {0x20}}},
		{"zero colors", [][]byte{[]byte("C\"\"!!\xd4"), {0x20}}},
		{"bad color digit", [][]byte{[]byte("C\"\"!a\xd4"), {0x20}}},
		{"unsupported colors", [][]byte{[]byte("C\"\")\"\xd4"), {0x20}}},
		{"truncated palette", [][]byte{[]byte(validHeader + "   "), {0x20}}},
		{"missing raster", [][]byte{[]byte(validHeader + "\xd4")}},
		{"empty raster", [][]byte{[]byte(validHeader + "\xd4"), {}}},
		{"invalid encoding", [][]byte{[]byte(validHeader + "\xd4"), {0x70}}},
		{"invalid palette encoding", [][]byte{[]byte(validHeader + "\x70"), {0x20}}},
		{"truncated raster", [][]byte{[]byte("C)\"!\"\xd4"), {0x20}}},
		{"index out of palette", [][]byte{[]byte(validHeader + "\xd4"), {0x60}}},
		{"overlong line", [][]byte{append([]byte(validHeader), make([]byte, 124)...), {0x20}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := decodeNewIcon(tt.lines); err == nil {
				t.Fatal("malformed NewIcon accepted")
			}
		})
	}
}

// Test-only straightforward bit writer, used for the large palette fixture.
// Small fixtures above are literal and independently check the mapping.
func newIconTestPack(values []uint16, width int) []byte {
	var groups []byte
	var value byte
	count := 0
	for _, entry := range values {
		for bit := width - 1; bit >= 0; bit-- {
			value = value<<1 | byte(entry>>bit&1)
			count++
			if count == 7 {
				groups = append(groups, value)
				value, count = 0, 0
			}
		}
	}
	if count > 0 {
		groups = append(groups, value<<uint(7-count))
	}
	for i, v := range groups {
		if v < 80 {
			groups[i] = v + 0x20
		} else {
			groups[i] = v + 0x51
		}
	}
	return groups
}
