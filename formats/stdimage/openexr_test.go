package stdimage_test

import (
	"bytes"
	"image"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/openexr"
	_ "github.com/rabenauge/picsetgo/formats/stdimage"
)

func TestOpenEXRStandardImage(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/openexr/grad_half_zip.exr")
	if err != nil {
		t.Fatal(err)
	}
	config, name, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || name != "openexr" || config.Width != 71 || config.Height != 40 {
		t.Fatalf("config=%v name=%s error=%v", config, name, err)
	}
	img, name, err := image.Decode(bytes.NewReader(data))
	if err != nil || name != "openexr" {
		t.Fatalf("name=%s error=%v", name, err)
	}
	wrapped, ok := img.(*picsetgo.Image)
	if !ok || len(wrapped.Warnings) == 0 {
		t.Fatal("lost Picsetgo metadata")
	}
	if _, ok := wrapped.Image.(*openexr.FloatImage); !ok {
		t.Fatal("lost HDR samples")
	}
}
