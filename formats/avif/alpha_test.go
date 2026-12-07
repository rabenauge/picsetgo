package avif

import (
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func box(kind string, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(out, uint32(len(out)))
	copy(out[4:], kind)
	copy(out[8:], payload)
	return out
}

func TestPremultipliedAlphaReferences(t *testing.T) {
	for _, tc := range []struct {
		name          string
		pitm, iref    []byte
		want, invalid bool
	}{
		{"primary", []byte{0, 0, 0, 0, 0, 1}, append([]byte{0, 0, 0, 0}, box("prem", []byte{0, 1, 0, 1, 0, 2})...), true, false},
		{"other item", []byte{0, 0, 0, 0, 0, 1}, append([]byte{0, 0, 0, 0}, box("prem", []byte{0, 3, 0, 1, 0, 2})...), false, false},
		{"32-bit IDs", []byte{1, 0, 0, 0, 0, 1, 0, 1}, append([]byte{1, 0, 0, 0}, box("prem", []byte{0, 1, 0, 1, 0, 1, 0, 1, 0, 2})...), true, false},
		{"no references", []byte{0, 0, 0, 0, 0, 1}, nil, false, false},
		{"short pitm", []byte{1, 0, 0, 0, 0, 1}, nil, false, true},
		{"short iref", []byte{0, 0, 0, 0, 0, 1}, []byte{0, 0, 0}, false, true},
		{"short reference", []byte{0, 0, 0, 0, 0, 1}, append([]byte{0, 0, 0, 0}, box("prem", []byte{0, 1, 0, 1})...), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// References can precede the primary item declaration.
			meta := []byte{0, 0, 0, 0}
			if tc.iref != nil {
				meta = append(meta, box("iref", tc.iref)...)
			}
			meta = append(meta, box("pitm", tc.pitm)...)
			data := append(box("mdat", []byte("prem")), box("meta", meta)...)
			got, err := premultipliedAlpha(data)
			if (err != nil) != tc.invalid || (!tc.invalid && got != tc.want) {
				t.Fatalf("associated=%v err=%v; want %v invalid=%v", got, err, tc.want, tc.invalid)
			}
		})
	}
}

func TestBoxBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		data    []byte
		invalid bool
	}{
		{"normal", []byte{0, 0, 0, 9, 'f', 'r', 'e', 'e', 42}, false},
		{"to EOF", []byte{0, 0, 0, 0, 'f', 'r', 'e', 'e', 42}, false},
		{"extended", []byte{0, 0, 0, 1, 'f', 'r', 'e', 'e', 0, 0, 0, 0, 0, 0, 0, 17, 42}, false},
		{"short header", []byte{0, 0, 0}, true},
		{"short extended", []byte{0, 0, 0, 1, 'f', 'r', 'e', 'e'}, true},
		{"undersized", []byte{0, 0, 0, 7, 'f', 'r', 'e', 'e'}, true},
		{"oversized", []byte{255, 255, 255, 255, 'f', 'r', 'e', 'e'}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			visited := false
			err := eachBox(tc.data, func(kind string, payload []byte) error {
				visited = true
				if kind != "free" || len(payload) != 1 || payload[0] != 42 {
					t.Fatalf("box=%q payload=%v", kind, payload)
				}
				return nil
			})
			if (err != nil) != tc.invalid || visited == tc.invalid {
				t.Fatalf("visited=%v err=%v; invalid=%v", visited, err, tc.invalid)
			}
		})
	}
}

func TestStraightenHighBitDepthAlpha(t *testing.T) {
	img := image.NewNRGBA64(image.Rect(2, 3, 3, 4))
	img.SetNRGBA64(2, 3, color.NRGBA64{R: 16384, G: 8192, B: 4096, A: 32768})
	straightenAlpha(img)
	want := color.NRGBA64{R: 32767, G: 16383, B: 8191, A: 32768}
	if got := img.NRGBA64At(2, 3); got != want {
		t.Fatalf("pixel=%v, want %v", got, want)
	}
}

func TestStraightenAlphaSaturates(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
	img.SetNRGBA(0, 0, color.NRGBA{R: 129, G: 128, B: 127, A: 128})
	straightenAlpha(img)
	if got := img.NRGBAAt(0, 0); got != (color.NRGBA{R: 255, G: 255, B: 253, A: 128}) {
		t.Fatalf("8-bit pixel=%v", got)
	}
	img64 := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
	img64.SetNRGBA64(0, 0, color.NRGBA64{R: 32769, G: 32768, B: 32767, A: 32768})
	straightenAlpha(img64)
	if got := img64.NRGBA64At(0, 0); got != (color.NRGBA64{R: 65535, G: 65535, B: 65533, A: 32768}) {
		t.Fatalf("16-bit pixel=%v", got)
	}
}
