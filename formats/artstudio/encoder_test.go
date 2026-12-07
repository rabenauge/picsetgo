package artstudio

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/doodle"
)

func TestEncodeArtStudioNativeBytes(t *testing.T) {
	src := image.NewPaletted(image.Rect(0, 0, 320, 200), c64Palette())
	src.SetColorIndex(0, 0, 1)
	src.SetColorIndex(319, 199, 1)
	var dst bytes.Buffer
	if err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src, Format: "artstudio"}, "artstudio", nil); err != nil {
		t.Fatal(err)
	}
	data := dst.Bytes()
	if len(data) != 9009 {
		t.Fatalf("length = %d", len(data))
	}
	for offset, want := range map[int]byte{0: 0, 1: 0x20, 2: 0x80, 8001: 1, 8002: 0x10, 9001: 0x10} {
		if data[offset] != want {
			t.Fatalf("byte[%d] = %02x, want %02x", offset, data[offset], want)
		}
	}
	if !bytes.Equal(data[9002:], make([]byte, 7)) {
		t.Fatal("noncanonical trailer")
	}
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			if decoded.Image.(*image.Paletted).ColorIndexAt(x, y) != src.ColorIndexAt(x, y) {
				t.Fatalf("native code changed at %d,%d", x, y)
			}
		}
	}
}

func TestEncodeArtStudioDoodleReferences(t *testing.T) {
	const dir = "../../testimgs/doodle"
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Cases []struct{ Name, File string }
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Cases) != 24 {
		t.Fatalf("expected 24 Doodle references, got %d", len(manifest.Cases))
	}
	for _, c := range manifest.Cases {
		t.Run(c.Name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, c.File))
			if err != nil {
				t.Fatal(err)
			}
			source, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := picsetgo.EncodeBytes(source, "artstudio", nil)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := picsetgo.Decode(encoded)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Format != "artstudio" || !bytes.Equal(decoded.Image.(*image.Paletted).Pix, source.Image.(*image.Paletted).Pix) {
				t.Fatal("Doodle to Art Studio changed native color codes")
			}
		})
	}
}

type artstudioShortWriter struct{}

func (artstudioShortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestEncodeArtStudioOriginNativePaletteAndShortWrite(t *testing.T) {
	source := image.NewPaletted(image.Rect(-7, 11, 313, 211), c64Palette())
	source.SetColorIndex(-7, 11, 1)
	source.Palette[1] = color.NRGBA{R: 23, G: 41, B: 98, A: 255}
	img := &picsetgo.Image{Image: source, Format: "artstudio"}
	encoded, err := picsetgo.EncodeBytes(img, "artstudio", nil)
	if err != nil {
		t.Fatal(err)
	}
	if encoded[2] != 0x80 || encoded[8002] != 0x10 {
		t.Fatal("source origin or display palette changed native code 1")
	}
	if err := picsetgo.Encode(artstudioShortWriter{}, img, "artstudio", nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short write: %v", err)
	}
}

func TestEncodeArtStudioRejectsInvalidPixels(t *testing.T) {
	for _, name := range []string{"size", "transparent", "off-palette", "missing entry", "typed-nil entry", "16-bit precision"} {
		t.Run(name, func(t *testing.T) {
			source := image.NewPaletted(image.Rect(0, 0, 320, 200), c64Palette())
			img := &picsetgo.Image{Image: source}
			switch name {
			case "size":
				img.Image = image.NewNRGBA(image.Rect(0, 0, 160, 200))
			case "transparent":
				source.Palette[0] = color.NRGBA{A: 128}
			case "off-palette":
				source.Palette[0] = color.NRGBA{R: 23, A: 255}
			case "missing entry":
				source.Pix[0] = 16
			case "typed-nil entry":
				source.Palette[0] = (*color.NRGBA)(nil)
			case "16-bit precision":
				source.Palette[0] = color.NRGBA64{R: 1, A: 65535}
			}
			var out bytes.Buffer
			err := picsetgo.Encode(&out, img, "artstudio", nil)
			var validation *picsetgo.EncodeValidationError
			if !errors.As(err, &validation) || out.Len() != 0 {
				t.Fatalf("invalid pixels: %v, wrote %d bytes", err, out.Len())
			}
		})
	}
}

func TestEncodeArtStudioReportsCellCoordinates(t *testing.T) {
	src := image.NewPaletted(image.Rect(0, 0, 320, 200), c64Palette())
	src.SetColorIndex(8, 8, 1)
	src.SetColorIndex(9, 8, 2)
	var dst bytes.Buffer
	err := picsetgo.Encode(&dst, &picsetgo.Image{Image: src, Format: "artstudio"}, "artstudio", nil)
	var validation *picsetgo.EncodeValidationError
	if !errors.As(err, &validation) || len(validation.Issues) != 1 {
		t.Fatalf("error = %v", err)
	}
	i := validation.Issues[0]
	if i.X != 8 || i.Y != 8 || i.Width != 8 || i.Height != 8 || dst.Len() != 0 {
		t.Fatalf("issue = %+v, bytes=%d", i, dst.Len())
	}
}
