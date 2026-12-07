package koala

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/doodle"
)

func TestEncodeKoalaNativeBytesAndLogicalPixels(t *testing.T) {
	src := image.NewPaletted(image.Rect(-4, 7, 156, 207), c64Palette())
	for x, code := range []uint8{0, 2, 3, 5} {
		src.SetColorIndex(x-4, 7, code)
	}
	src.SetColorIndex(155, 206, 5)
	img := &picsetgo.Image{Image: src, Format: "koala"}
	var dst bytes.Buffer
	if err := picsetgo.Encode(&dst, img, "koala", nil); err != nil {
		t.Fatal(err)
	}
	data := dst.Bytes()
	if len(data) != 10003 {
		t.Fatalf("length = %d, want 10003", len(data))
	}
	for offset, want := range map[int]byte{0: 0, 1: 0x60, 2: 0x1b, 8001: 1, 8002: 0x23, 9001: 0x50, 9002: 5, 10001: 0, 10002: 0} {
		if data[offset] != want {
			t.Fatalf("byte[%d] = %02x, want %02x", offset, data[offset], want)
		}
	}
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	physical := decoded.Image.(*image.Paletted)
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			if got, want := physical.ColorIndexAt(x, y), src.ColorIndexAt(x/2-4, y+7); got != want {
				t.Fatalf("native code at (%d,%d) = %d, want %d", x, y, got, want)
			}
		}
	}
	var reencoded bytes.Buffer
	if err := picsetgo.Encode(&reencoded, decoded, "koala", nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, reencoded.Bytes()) {
		t.Fatal("physical decoder output changed native codes when reencoded")
	}
}

func TestEncodeKoalaRejectsUnrepresentableInputBeforeWriting(t *testing.T) {
	for _, name := range []string{"size", "five cell colors", "no shared background", "unequal physical pair", "transparent", "unknown RGB", "chosen background"} {
		t.Run(name, func(t *testing.T) {
			src := image.NewPaletted(image.Rect(0, 0, 160, 200), c64Palette())
			img := &picsetgo.Image{Image: src, Format: "koala"}
			var opts *picsetgo.C64EncodeOptions
			switch name {
			case "size":
				img.Image = image.NewNRGBA(image.Rect(0, 0, 161, 200))
			case "five cell colors":
				for i := 0; i < 5; i++ {
					src.SetColorIndex(i%4, i/4, uint8(i))
				}
			case "no shared background":
				for y := 0; y < 8; y++ {
					for i := 0; i < 4; i++ {
						src.SetColorIndex(i, y, uint8(i))
						src.SetColorIndex(i+4, y, uint8(i+4))
					}
				}
			case "unequal physical pair":
				p := image.NewPaletted(image.Rect(0, 0, 320, 200), c64Palette())
				p.SetColorIndex(1, 0, 1)
				img.Image = p
			case "transparent":
				img.Image = image.NewNRGBA(image.Rect(0, 0, 160, 200))
			case "unknown RGB":
				src.Palette[0] = color.NRGBA{1, 2, 3, 255}
				img.Format = "other"
			case "chosen background":
				for i := 0; i < 4; i++ {
					src.SetColorIndex(i, 0, uint8(i))
				}
				bg := uint8(15)
				opts = &picsetgo.C64EncodeOptions{Background: &bg}
			}
			var dst bytes.Buffer
			err := picsetgo.Encode(&dst, img, "koala", &picsetgo.EncodeOptions{FormatOptions: opts})
			var validation *picsetgo.EncodeValidationError
			if !errors.As(err, &validation) || len(validation.Issues) == 0 || dst.Len() != 0 {
				t.Fatalf("invalid export: error=%v written=%d", err, dst.Len())
			}
			if name == "no shared background" && validation.Issues[0].Code != "c64-background" {
				t.Fatalf("expected global background conflict: %+v", validation.Issues)
			}
		})
	}
}

func TestEncodeKoalaPreservesDoodleNativeCodes(t *testing.T) {
	data := make([]byte, 9218)
	data[1] = 0x5c
	for i := 2; i < 1002; i++ {
		data[i] = 0x22 // Solid native red, with identical horizontal pairs.
	}
	src, err := (doodle.Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := picsetgo.EncodeBytes(src, "koala", nil)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := (Decoder{}).Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for i, code := range decoded.Image.(*image.Paletted).Pix {
		if code != 2 {
			t.Fatalf("native code at pixel %d = %d, want 2", i, code)
		}
	}
}

type shortWriter struct{}

func (shortWriter) Write([]byte) (int, error) { return 0, nil }

func TestEncodeKoalaNativeCodesIgnoreDisplayRGBAndDetectShortWrite(t *testing.T) {
	src := image.NewPaletted(image.Rect(0, 0, 160, 200), c64Palette())
	src.SetColorIndex(0, 0, 2)
	display := make(color.Palette, 16)
	for i := range display {
		display[i] = color.NRGBA{R: uint8(i), A: 255}
	}
	opts := &picsetgo.C64EncodeOptions{DisplayPalette: display}
	var dst bytes.Buffer
	if err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src, Format: "koala"}, "koala", &picsetgo.EncodeOptions{FormatOptions: opts}); err != nil {
		t.Fatal(err)
	}
	if dst.Bytes()[2] != 0x40 || dst.Bytes()[8002] != 0x20 {
		t.Fatal("display palette changed native code 2")
	}
	if err := picsetgo.Encode(shortWriter{}, &picsetgo.Image{Image: src, Format: "koala"}, "koala", &picsetgo.EncodeOptions{FormatOptions: opts}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write = %v", err)
	}
}

func TestEncodeKoalaMapsRGBAExactlyToChosenPalette(t *testing.T) {
	for _, custom := range []bool{false, true} {
		palette := c64Palette()
		var opts *picsetgo.C64EncodeOptions
		if custom {
			for i := range palette {
				palette[i] = color.NRGBA{uint8(i), 20, 30, 255}
			}
			opts = &picsetgo.C64EncodeOptions{DisplayPalette: palette}
		}
		src := image.NewNRGBA(image.Rect(0, 0, 160, 200))
		draw.Draw(src, src.Bounds(), image.NewUniform(palette[0]), image.Point{}, draw.Src)
		src.Set(0, 0, palette[1])
		var dst bytes.Buffer
		if err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src}, "koala", &picsetgo.EncodeOptions{FormatOptions: opts}); err != nil {
			t.Fatal(err)
		}
		if dst.Bytes()[2] != 0x40 || dst.Bytes()[8002] != 0x10 {
			t.Fatal("exact RGB lookup did not retain chosen code 1")
		}
	}
}

func TestEncodeKoalaRejectsInvalidPaletteAndNativeIndex(t *testing.T) {
	for _, name := range []string{"short palette", "duplicate color", "missing color", "native index", "background code"} {
		t.Run(name, func(t *testing.T) {
			src := image.NewPaletted(image.Rect(0, 0, 160, 200), c64Palette())
			opts := &picsetgo.C64EncodeOptions{DisplayPalette: c64Palette()}
			switch name {
			case "short palette":
				opts.DisplayPalette = opts.DisplayPalette[:15]
			case "duplicate color":
				opts.DisplayPalette[1] = opts.DisplayPalette[0]
			case "missing color":
				opts.DisplayPalette[0] = nil
			case "native index":
				src.Pix[0] = 16
			case "background code":
				bg := uint8(16)
				opts.Background = &bg
			}
			var dst bytes.Buffer
			err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src, Format: "koala"}, "koala", &picsetgo.EncodeOptions{FormatOptions: opts})
			var validation *picsetgo.EncodeValidationError
			if !errors.As(err, &validation) || dst.Len() != 0 {
				t.Fatalf("invalid input: error=%v bytes=%d", err, dst.Len())
			}
		})
	}
}

func TestEncodeKoalaPhysicalCellIssueUsesSourceCoordinates(t *testing.T) {
	src := image.NewPaletted(image.Rect(0, 0, 320, 200), c64Palette())
	for i := 0; i < 5; i++ {
		x, y := 16+(i%4)*2, 8+i/4
		src.SetColorIndex(x, y, uint8(i))
		src.SetColorIndex(x+1, y, uint8(i))
	}
	err := picsetgo.Encode(&bytes.Buffer{}, &picsetgo.Image{Image: src, Format: "koala"}, "koala", nil)
	var validation *picsetgo.EncodeValidationError
	if !errors.As(err, &validation) || len(validation.Issues) != 1 {
		t.Fatalf("error = %v", err)
	}
	i := validation.Issues[0]
	if i.X != 16 || i.Y != 8 || i.Width != 8 || i.Height != 8 {
		t.Fatalf("physical source issue = %+v", i)
	}
}
