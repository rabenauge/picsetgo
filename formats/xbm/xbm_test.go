package xbm

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

const x11Bitmap = `/* a 9-pixel-wide bitmap */
#define sample_icon_width 9
#define sample_icon_height 2
#define sample_icon_x_hot 8
#define sample_icon_y_hot 1
static const unsigned char sample_icon_bits[] = {
    0x01, 0xFF, // unused high bits must not start the next row
    0x02, 0x00,
};`

func TestDecodeX11RowsAndHotspot(t *testing.T) {
	img, err := picsetgo.DecodeReader(strings.NewReader(x11Bitmap))
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "xbm" || img.Meta["x_hot"] != 8 || img.Meta["y_hot"] != 1 {
		t.Fatalf("decoded format %q and metadata %#v", img.Format, img.Meta)
	}
	checkRows(t, img, "#.......#", ".#.......")
}

func TestDecodeX10PaddedWords(t *testing.T) {
	const old = `#define old_width 17
#define old_height 2
static short old_bits[] = {0x8001, 0xff01, 0x0200, 0xff00};`
	img, err := Decode(strings.NewReader(old))
	if err != nil {
		t.Fatal(err)
	}
	checkRows(t, img, "#..............##", ".........#.......")
}

func TestDecodeXlibNamesWithPeriods(t *testing.T) {
	const input = `#define gs_t.xbm_width 3
#define gs_t.xbm_height 2
#define gs_t.xbm_x_hot 2
#define gs_t.xbm_y_hot 0
static unsigned char gs.t.bm_bits[] = { 0x05, 0x02 };`
	img, err := picsetgo.DecodeBySignature([]byte(input))
	if err != nil || img == nil {
		t.Fatalf("DecodeBySignature() returned image=%v, err=%v", img, err)
	}
	checkRows(t, img, "#.#", ".#.")
	if img.Meta["x_hot"] != 2 || img.Meta["y_hot"] != 0 {
		t.Fatalf("unexpected hotspot metadata: %v", img.Meta)
	}
}

func TestDecodeConfigOnlyNeedsHeader(t *testing.T) {
	end := strings.IndexByte(x11Bitmap, '{') + 1
	config, err := DecodeConfig(strings.NewReader(x11Bitmap[:end]))
	if err != nil {
		t.Fatal(err)
	}
	if config.Width != 9 || config.Height != 2 || config.ColorModel != color.GrayModel {
		t.Fatalf("unexpected config %#v", config)
	}
}

func TestDecodeCHeaderVariants(t *testing.T) {
	for _, tc := range []struct{ name, input string }{
		{"include guard", "#ifndef DASHES_H\n#define DASHES_H\n" + x11Bitmap + "\n#endif"},
		{"unrelated definition", "#define CURSOR_VERSION 23\n" + x11Bitmap},
		{"unrelated expression", "#define CURSOR_MASK (1U << 2)\n" + x11Bitmap},
		{"unrelated multiline expression", "#define CURSOR_MASK(x) \\\n  ((x) << 2)\n" + x11Bitmap},
		{"unsigned dimensions", strings.Replace(x11Bitmap, "width 9", "width 9U", 1)},
		{"integer suffixes", strings.NewReplacer("0x01", "0x01U", "0xFF", "0xFFul", "0x02", "0x02LLu", "0x00", "0x00L").Replace(x11Bitmap)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := picsetgo.DecodeBySignature([]byte(tc.input))
			if err != nil || img == nil {
				t.Fatalf("DecodeBySignature() returned image=%v, err=%v", img, err)
			}
			checkRows(t, img, "#.......#", ".#.......")
		})
	}
}

func TestSignatureRequiresMatchingDefinitionsAndArray(t *testing.T) {
	d := Decoder{}
	if !d.MatchSignature([]byte(x11Bitmap)) {
		t.Fatal("XBM signature did not match")
	}
	for _, input := range []string{
		`/* XPM */ static char *example[] = {"1 1 1 1", "x c #fff", "x"};`,
		"/* " + strings.TrimPrefix(x11Bitmap, "/* a 9-pixel-wide bitmap */\n") + " */",
		strings.Replace(x11Bitmap, "sample_icon_bits", "sample_icon_pixels", 1),
		strings.Replace(x11Bitmap, "sample_icon_height", "unrelated_height", 1),
		strings.Replace(x11Bitmap, "unsigned char", "unsigned int", 1),
	} {
		if d.Match([]byte(input)) || d.MatchSignature([]byte(input)) {
			t.Errorf("recognized non-XBM input %q", input)
		}
	}
}

func TestDecodeRejectsInvalidBitmapData(t *testing.T) {
	for _, tc := range []struct{ name, old, replacement string }{
		{"truncated", "0x02, 0x00,", "0x02,"},
		{"out of range", "0xFF", "0x100"},
		{"missing comma", "0x01, 0xFF", "0x01 0xFF"},
		{"missing brace", "};", ""},
		{"extra element", "0x02, 0x00,", "0x02, 0x00, 0x02,"},
		{"zero width", "width 9", "width 0"},
		{"pixel limit", "width 9", "width 100000000"},
		{"invalid data suffix", "0xFF", "0xFFUU"},
		{"suffixed overflow", "0xFF", "0x100U"},
		{"invalid dimension suffix", "width 9", "width 9foo"},
		{"detached dimension suffix", "width 9", "width 9 U"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := strings.Replace(x11Bitmap, tc.old, tc.replacement, 1)
			if _, err := (Decoder{}).Decode([]byte(input)); err == nil {
				t.Fatal("invalid input decoded")
			}
		})
	}
}

func TestEncodeX11BitsAndAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(2, 3, 11, 5))
	img.SetNRGBA(2, 3, color.NRGBA{A: 255})
	img.SetNRGBA(3, 3, color.NRGBA{A: 64})
	img.SetNRGBA(4, 3, color.NRGBA{R: 255, A: 255})
	img.SetNRGBA(5, 3, color.NRGBA{G: 255, A: 255})
	img.SetNRGBA(10, 3, color.NRGBA{A: 255})
	img.SetNRGBA(3, 4, color.NRGBA{A: 192})
	var out bytes.Buffer
	if err := Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "0x05, 0x01, 0x02, 0x00") {
		t.Fatalf("unexpected encoded bytes in %q", out.String())
	}
	decoded, err := Decode(&out)
	if err != nil {
		t.Fatal(err)
	}
	checkRows(t, decoded, "#.#.....#", ".#.......")
}

func TestEncodePreservesHotspot(t *testing.T) {
	img, err := (Decoder{}).Decode([]byte(x11Bitmap))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := picsetgo.EncodeBytes(img, "xbm", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := (Decoder{}).Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Meta["x_hot"] != 8 || decoded.Meta["y_hot"] != 1 {
		t.Fatalf("unexpected hotspot in %#v", decoded.Meta)
	}
}

func TestEncodeRejectsInvalidOptionsAndShortWrites(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}
	if err := (Encoder{}).Encode(io.Discard, img, true); !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) {
		t.Fatalf("unexpected options error %v", err)
	}
	if err := Encode(shortWriter{}, img); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("unexpected writer error %v", err)
	}
}

func TestEncodeRejectsTextLargerThanInputLimit(t *testing.T) {
	img := boundedUniform{image.NewUniform(color.White), image.Rect(0, 0, 1, 100_000_000)}
	if err := Encode(shortWriter{}, img); err == nil || errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("expected an output size error before writing, got %v", err)
	}
}

type boundedUniform struct {
	*image.Uniform
	rect image.Rectangle
}

func (img boundedUniform) Bounds() image.Rectangle { return img.rect }

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func checkRows(t *testing.T, img image.Image, rows ...string) {
	t.Helper()
	if want := image.Rect(0, 0, len(rows[0]), len(rows)); img.Bounds() != want {
		t.Fatalf("bounds %v, want %v", img.Bounds(), want)
	}
	for y, row := range rows {
		for x, pixel := range row {
			want := color.Gray{Y: 255}
			if pixel == '#' {
				want.Y = 0
			}
			if got := img.At(x, y); got != want {
				t.Errorf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}
