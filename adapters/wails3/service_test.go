package wails3_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/adapters/wails3"
	_ "github.com/rabenauge/picsetgo/formats/netpbm"
)

func TestLoadImageReturnsBrowserPNG(t *testing.T) {
	path := filepath.Join(t.TempDir(), "red.ppm")
	if err := os.WriteFile(path, append([]byte("P6\n1 1\n255\n"), 255, 0, 0), 0600); err != nil {
		t.Fatal(err)
	}
	url, err := (wails3.GfxService{}).LoadImage(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(url, "data:image/png;base64,") {
		t.Fatalf("wrong data URL: %q", url)
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(url, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("pixel=%v", got)
	}
	if _, err := (wails3.GfxService{}).LoadImage(path + ".missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file error lost: %v", err)
	}
}
