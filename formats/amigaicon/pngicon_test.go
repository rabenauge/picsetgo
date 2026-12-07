package amigaicon

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestPNGIconMatching(t *testing.T) {
	plain := makePNGIconTestImage(t, 2, 1, color.NRGBA{R: 140, A: 110})
	selected := makePNGIconTestImage(t, 1, 2, color.NRGBA{B: 224, A: 150})
	withMetadata := insertPNGIconTestChunk(plain, "icOn", []byte{0x80, 0x00, 0x10, 0x09, 0x00, 0x00, 0x75, 0x30})
	badMarker := bytes.Clone(withMetadata)
	badMarker[len(badMarker)-13] ^= 1
	for _, tc := range []struct {
		name string
		data []byte
		want bool
	}{
		{"plain PNG", plain, false},
		{"metadata", withMetadata, true},
		{"wrong chunk checksum", badMarker, false},
		{"string inside unrelated chunk", insertPNGIconTestChunk(plain, "tEXt", []byte("Note\x00icOn")), false},
		{"dual PNG without metadata", append(bytes.Clone(plain), selected...), true},
		{"secondary signature alone", append(bytes.Clone(plain), selected[:8]...), false},
		{"truncated second PNG", append(bytes.Clone(plain), selected[:len(selected)-1]...), false},
		{"padding before second PNG", append(append(bytes.Clone(plain), 0), selected...), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchesPNGIcon(tc.data); got != tc.want {
				t.Fatalf("matchesPNGIcon = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestDecodePNGIconPreservesStatesAndAlpha(t *testing.T) {
	normalColor := color.NRGBA{R: 140, G: 27, A: 110}
	selectedColor := color.NRGBA{G: 16, B: 224, A: 150}
	normal := makePNGIconTestImage(t, 2, 1, normalColor)
	selected := makePNGIconTestImage(t, 1, 2, selectedColor)
	data := append(bytes.Clone(normal), selected...)
	icon, err := decodePNGIcon(data)
	if err != nil {
		t.Fatal(err)
	}
	if icon.Format != "amigaicon" || icon.Meta["variant"] != "pngicon" || icon.Meta["width"] != 2 || icon.Meta["height"] != 1 || icon.Meta["imageCount"] != 2 || icon.Meta["selectedImage"] != false || icon.Frames != nil {
		t.Fatalf("unexpected icon: %+v", icon)
	}
	meta, ok := icon.Hardware.(IconMetadata)
	if !ok || meta.Selected == nil || meta.Selected.Bounds() != image.Rect(0, 0, 1, 2) {
		t.Fatalf("unexpected selected-state metadata: %#v", icon.Hardware)
	}
	if got := color.NRGBAModel.Convert(icon.At(0, 0)); got != normalColor {
		t.Fatalf("normal pixel = %v, want %v", got, normalColor)
	}
	if got := color.NRGBAModel.Convert(meta.Selected.At(0, 0)); got != selectedColor {
		t.Fatalf("selected pixel = %v, want %v", got, selectedColor)
	}
}

func TestDecodePNGIconWithMetadataAndSingleState(t *testing.T) {
	data := makePNGIconTestImage(t, 2, 1, color.NRGBA{A: 110})
	data = insertPNGIconTestChunk(data, "icOn", []byte{0x80, 0x00, 0x10, 0x09, 0x00, 0x00, 0x75, 0x30})
	icon, err := decodePNGIcon(data)
	if err != nil {
		t.Fatal(err)
	}
	if icon.Meta["imageCount"] != 1 || icon.Meta["selectedImage"] != false || icon.Hardware != nil || icon.Frames != nil || len(icon.Warnings) != 0 {
		t.Fatalf("unexpected single-state icon: %+v", icon)
	}
}

func TestDecodePNGIconFallsBackToValidState(t *testing.T) {
	pixel := color.NRGBA{R: 140, G: 27, A: 110}
	valid := makePNGIconTestImage(t, 2, 1, pixel)
	bad := bytes.Clone(valid)
	idat := bytes.Index(bad, []byte("IDAT"))
	bad[idat+4] ^= 0xff
	if !matchesPNGIcon(append(bytes.Clone(bad), valid...)) {
		t.Fatal("a complete selected PNG did not identify an icon with a damaged normal state")
	}
	for _, tc := range []struct {
		name     string
		data     []byte
		selected bool
	}{
		{"normal failure", append(bytes.Clone(bad), valid...), true},
		{"selected failure", append(bytes.Clone(valid), bad...), false},
		{"selected truncation", append(bytes.Clone(valid), bad[:len(bad)-1]...), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			icon, err := decodePNGIcon(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if icon.Meta["selectedImage"] != tc.selected || len(icon.Warnings) != 1 || icon.Hardware != nil || icon.Frames != nil {
				t.Fatalf("unexpected fallback state: %+v", icon)
			}
			if got := color.NRGBAModel.Convert(icon.At(0, 0)); got != pixel {
				t.Fatalf("fallback pixel = %v, want %v", got, pixel)
			}
		})
	}
}

func TestDecodePNGIconRejectsTruncatedAndOversizedMainImage(t *testing.T) {
	plain := makePNGIconTestImage(t, 2, 1, color.NRGBA{A: 110})
	for n := range len(plain) {
		if icon, err := decodePNGIcon(plain[:n]); icon != nil || err == nil {
			t.Fatalf("decoded truncated PNG at byte %d: %v, %v", n, icon, err)
		}
	}
	oversized := bytes.Clone(plain)
	binary.BigEndian.PutUint32(oversized[16:20], 10001)
	binary.BigEndian.PutUint32(oversized[20:24], 10001)
	binary.BigEndian.PutUint32(oversized[29:33], crc32.ChecksumIEEE(oversized[12:29]))
	if icon, err := decodePNGIcon(oversized); icon != nil || err == nil || !strings.Contains(err.Error(), "image dimensions") {
		t.Fatalf("oversized PNG returned %v, %v", icon, err)
	}
}

func makePNGIconTestImage(t *testing.T, width, height int, pixel color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	img.SetNRGBA(0, 0, pixel)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func insertPNGIconTestChunk(img []byte, name string, payload []byte) []byte {
	iend := len(img) - 12
	data := append(bytes.Clone(img[:iend]), 0, 0, 0, 0)
	binary.BigEndian.PutUint32(data[iend:], uint32(len(payload)))
	data = append(data, name...)
	data = append(data, payload...)
	data = binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE(data[iend+4:]))
	return append(data, img[iend:]...)
}
