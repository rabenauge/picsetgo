package testfixture

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadReferenceExpandsNestedBinary(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "payload.bin", []byte{0, 128, 255})
	writeFixture(t, root, "empty.bin", []byte{})
	if err := os.Mkdir(filepath.Join(root, "manifests"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "manifests/reference.json", []byte(`{
		"items": [{"data": {"$binary": "payload.bin"}}, {"data": {"$binary": "empty.bin"}}],
		"label": "unchanged", "count": 2, "enabled": true, "missing": null
	}`))
	var got struct {
		Items   []struct{ Data []byte }
		Label   string
		Count   int
		Enabled bool
		Missing []byte
	}
	LoadReference(t, root, "manifests/reference.json", &got)
	if len(got.Items) != 2 {
		t.Fatalf("items = %v, want two entries", got.Items)
	}
	if !bytes.Equal(got.Items[0].Data, []byte{0, 128, 255}) {
		t.Errorf("binary = %v, want [0 128 255]", got.Items[0].Data)
	}
	if got.Items[1].Data == nil || len(got.Items[1].Data) != 0 {
		t.Errorf("empty binary = %#v, want non-nil empty bytes", got.Items[1].Data)
	}
	if got.Label != "unchanged" || got.Count != 2 || !got.Enabled || got.Missing != nil {
		t.Errorf("ordinary JSON fields changed: %+v", got)
	}
}

func TestLoadReferenceExpandsPNGWithoutPremultiplying(t *testing.T) {
	root := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	copy(img.Pix, []byte{
		12, 34, 56, 0, 200, 100, 50, 128,
		255, 0, 127, 255, 1, 2, 3, 4,
	})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "pixels.png", encoded.Bytes())
	writeFixture(t, root, "reference.json", []byte(`{"$rgbaPNG": "pixels.png"}`))
	var got []byte
	LoadReference(t, root, "reference.json", &got)
	want := []byte{
		12, 34, 56, 0, 200, 100, 50, 128,
		255, 0, 127, 255, 1, 2, 3, 4,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("RGBA bytes = %v, want %v", got, want)
	}
}

func writeFixture(t *testing.T, root, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
