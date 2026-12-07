// Package testfixture loads JSON reference manifests used by format tests.
package testfixture

import (
	"bytes"
	"encoding/json"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// LoadReference decodes a JSON manifest into dst, expanding $binary references
// into bytes and $rgbaPNG references into row-major, unpremultiplied RGBA bytes.
// Both the manifest and its references are resolved relative to root.
func LoadReference(t testing.TB, root, name string, dst any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	var expand func(any) any
	expand = func(v any) any {
		switch v := v.(type) {
		case map[string]any:
			for _, key := range []string{"$binary", "$rgbaPNG"} {
				if name, ok := v[key].(string); ok {
					data, err := os.ReadFile(filepath.Join(root, name))
					if err != nil {
						t.Fatal(err)
					}
					if key == "$binary" {
						return data
					}
					img, err := png.Decode(bytes.NewReader(data))
					if err != nil {
						t.Fatal(err)
					}
					pixels := make([]byte, 0, img.Bounds().Dx()*img.Bounds().Dy()*4)
					for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
						for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
							c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
							pixels = append(pixels, c.R, c.G, c.B, c.A)
						}
					}
					return pixels
				}
			}
			for key, item := range v {
				v[key] = expand(item)
			}
		case []any:
			for i, item := range v {
				v[i] = expand(item)
			}
		}
		return v
	}
	data, err = json.Marshal(expand(value))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		t.Fatal(err)
	}
}
