package benchmarks

import (
	"bytes"
	"image"
	"image/gif"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// Check the size/quality tradeoff on the same opaque photograph as gif-photo.
func TestGIFPhoto(t *testing.T) {
	src := photo(t)
	var standard bytes.Buffer
	if err := gif.Encode(&standard, src.Image, nil); err != nil {
		t.Fatal(err)
	}
	encode := func() []byte {
		data, err := picsetgo.EncodeBytes(src, "gif", nil)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	out := encode()
	if !bytes.Equal(out, encode()) {
		t.Fatal("unstable palette")
	}
	mse := func(data []byte) float64 {
		dst, err := gif.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		pixels := src.Image.(*image.NRGBA)
		var total float64
		for y := range pixels.Rect.Dy() {
			for x := range pixels.Rect.Dx() {
				c := pixels.NRGBAAt(x, y)
				r, g, b, _ := dst.At(x, y).RGBA()
				dr, dg, db := int(c.R)-int(r>>8), int(c.G)-int(g>>8), int(c.B)-int(b>>8)
				total += float64(dr*dr + dg*dg + db*db)
			}
		}
		return total / float64(3*pixels.Rect.Dx()*pixels.Rect.Dy())
	}
	old, now := mse(standard.Bytes()), mse(out)
	t.Logf("standard and adaptive GIF: %d / %d bytes, RGB MSE %.2f / %.2f", standard.Len(), len(out), old, now)
	if now >= old || len(out) >= standard.Len() {
		t.Fatal("expected lower error and smaller file for gif-photo")
	}
}
