package picsetgo_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
)

func TestFileToPNGAndDataURLPipeline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "image.wrong-extension")
	data := append([]byte("P6\n2 1\n255\n"), 255, 0, 0, 0, 255, 0)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	decoded, err := picsetgo.DecodeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "ppm" || decoded.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("wrong format or bounds: %+v", decoded)
	}
	url, err := picsetgo.FileToDataURL(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Fatalf("wrong MIME: %q", url)
	}
	encoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}} {
		if got := color.NRGBAModel.Convert(out.At(x, 0)); got != want {
			t.Fatalf("pixel%d=%v want %v", x, got, want)
		}
	}
	original, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, data) {
		t.Fatal("loading changed input file")
	}
}

func TestFileErrorsRetainTheirCause(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	if _, err := picsetgo.DecodeFile(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lost file error: %v", err)
	}
	if _, err := picsetgo.FileToDataURL(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lost data URL file error: %v", err)
	}
	bad := filepath.Join(dir, "damaged.bmp")
	if err := os.WriteFile(bad, []byte("BM"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := picsetgo.FileToDataURL(bad)
	var typed *picsetgo.DecodeError
	if !errors.As(err, &typed) || typed.Format != "bmp" {
		t.Fatalf("lost recognized-format error: %v", err)
	}
}

func TestBundledFilesDecodeThroughRegistryAndExport(t *testing.T) {
	// These already have independent decoder pixel tests. Here the entire
	// registration -> file loading -> PNG path must preserve every decoded pixel.
	for _, tc := range []struct {
		file, format  string
		width, height int
	}{
		{"koala/rabenauge.koa", "koala", 320, 200},
		{"degas/girl1.pi1", "degas", 320, 200},
		{"neochrome/SNAP1.NEO", "neochrome", 320, 200},
		{"gif/BYTELOCK.GIF", "gif", 320, 200},
		{"iff/24.iff", "ilbm", 455, 341},
		{"iff/ANIMALS.IFF", "ilbm", 320, 200},
		{"tim/bob1.tim", "tim", 256, 256},
		{"tim/bob2.tim", "tim", 256, 128},
		{"tim/bob3.tim", "tim", 256, 256},
		{"tim/bob4.tim", "tim", 256, 256},
		{"tim/bob5.tim", "tim", 256, 256},
		{"tim/run.tim", "tim", 256, 256},
		{"tim/texture.tim", "tim", 256, 256},
		{"tim/texture16.tim", "tim", 256, 256},
	} {
		t.Run(tc.file, func(t *testing.T) {
			img, err := picsetgo.DecodeFile(filepath.Join("testimgs", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != tc.format || img.Bounds().Size() != image.Pt(tc.width, tc.height) {
				t.Fatalf("got %s %v", img.Format, img.Bounds())
			}
			data, err := picsetgo.EncodePNG(img)
			if err != nil {
				t.Fatal(err)
			}
			out, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < tc.height; y++ {
				for x := 0; x < tc.width; x++ {
					if got, want := color.NRGBAModel.Convert(out.At(x, y)), color.NRGBAModel.Convert(img.Image.At(x, y)); got != want {
						t.Fatalf("pixel(%d,%d) changed: %v -> %v", x, y, want, got)
					}
				}
			}
		})
	}
}
