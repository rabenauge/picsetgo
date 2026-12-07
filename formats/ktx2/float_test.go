package ktx2

import (
	"bytes"
	"image/color"
	"testing"
)

func TestDecodeBC6HSwizzlesNativeAlpha(t *testing.T) {
	block := decodeHex(t, "038000c0fb5f427c1132547698badcfe")
	for _, tc := range []struct {
		swizzle string
		alpha   float32
		preview uint16
	}{
		{"rgbb", 0.77294921875, 50655},
		{"rgb0", 0, 0},
		{"rgb1", 1, 65535},
	} {
		t.Run(tc.swizzle, func(t *testing.T) {
			keys := []string{"KTXswizzle\x00" + tc.swizzle + "\x00"}
			data := ktxFixture(143, 1, 1, 16, 0, keys, [][]byte{block}, nil)
			img, err := DecodeMipLevel(bytes.NewReader(data), 0)
			if err != nil {
				t.Fatal(err)
			}
			pixels := img.Image.(*FloatImage)
			if _, _, _, a := pixels.RGBAFloat32At(0, 0); a != tc.alpha {
				t.Errorf("native alpha=%v, want %v", a, tc.alpha)
			}
			if got := pixels.At(0, 0).(color.NRGBA64); got.A != tc.preview {
				t.Errorf("preview alpha=%v, want %v", got.A, tc.preview)
			}
		})
	}
}
