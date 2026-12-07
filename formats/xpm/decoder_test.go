package xpm

import (
	"testing"
)

func TestDecodeSimpleXPM(t *testing.T) {
	data := []byte(`/* XPM */
static char * test_xpm[] = {
"2 1 2 1",
"  c #000000",
". c #ff0000",
" .",
};
`)
	img, err := Decoder{}.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "xpm" {
		t.Fatalf("unexpected format: %s", img.Format)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 1 {
		t.Fatalf("unexpected bounds: %v", img.Bounds())
	}
}

func TestDecodeRejectsOversizedDimensions(t *testing.T) {
	data := []byte(`/* XPM */
static char * test_xpm[] = {
"100001 1001 1 1",
"  c #000000",
};
`)
	if _, err := (Decoder{}).Decode(data); err == nil {
		t.Fatal("Decode accepted oversized dimensions")
	}
}
