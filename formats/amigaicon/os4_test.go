package amigaicon

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// The zlib bytes were generated independently from two ARGB pixels per state.
var os4NormalZlib = []byte{120, 156, 251, 47, 100, 18, 198, 80, 60, 139, 1, 0, 13, 241, 2, 169}
var os4SelectedZlib = []byte{120, 156, 171, 95, 207, 201, 209, 196, 104, 244, 7, 0, 12, 146, 2, 241}

func os4ARGBFixture(z []byte, arosSize bool) []byte {
	header := make([]byte, 10)
	binary.BigEndian.PutUint32(header, 1)
	size := len(z) - 1
	if arosSize {
		size++
	}
	binary.BigEndian.PutUint32(header[4:], uint32(size))
	return glowChunk("ARGB", append(header, z...))
}

func TestOS4ARGBImportPreservesStates(t *testing.T) {
	face := glowChunk("FACE", []byte{1, 0, 2, 0, 0, 1})
	legacy := glowIMAG(0, 1, 2, 0, 0, 1, []byte{0, 0}, []byte{10, 20, 30})
	fixture := colorIconFixture(true, nil, glowForm(face, legacy, os4ARGBFixture(os4NormalZlib, false), os4ARGBFixture(os4SelectedZlib, true)))
	img, err := picsetgo.Decode(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["variant"] != "argb" || img.Meta["imageCount"] != 2 || img.Meta["selectedImage"] != false || len(img.Frames) != 0 {
		t.Fatalf("unexpected state metadata %v", img.Meta)
	}
	want := []byte{0x12, 0x34, 0x56, 255, 0x73, 0x9a, 0, 0}
	if rgba, ok := img.Image.(*image.NRGBA); !ok || !bytes.Equal(rgba.Pix, want) {
		t.Fatalf("normal state pixels = %v", img.Image)
	}
	if img.Hardware == nil || img.Hardware.Fields()["hasSelectedImage"] != true {
		t.Fatalf("missing selected-state metadata: %v", img.Hardware)
	}
	wantSelected := []byte{0xaf, 9, 8, 0x7f, 1, 0x32, 0xfc, 0x82}
	if got := img.Hardware.(IconMetadata).Selected.(*image.NRGBA).Pix; !bytes.Equal(got, wantSelected) {
		t.Fatalf("selected state pixels = %v, want %v", got, wantSelected)
	}

	exported, err := picsetgo.EncodeBytes(img, "amigaicon", nil)
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := picsetgo.Decode(exported)
	if err != nil || roundTrip.Meta["imageCount"] != 2 || !bytes.Equal(roundTrip.Image.(*image.NRGBA).Pix, want) {
		t.Fatalf("icon round trip = %v, %v", roundTrip, err)
	}
	if got := roundTrip.Hardware.(IconMetadata).Selected.(*image.NRGBA).Pix; !bytes.Equal(got, wantSelected) {
		t.Fatalf("selected state round trip = %v, want %v", got, wantSelected)
	}
}

func TestOS4ARGBCorruptionFallsBack(t *testing.T) {
	face := glowChunk("FACE", []byte{1, 0, 2, 0, 0, 1})
	bad := bytes.Clone(os4NormalZlib)
	bad[len(bad)-1] ^= 1
	legacy := glowIMAG(0, 1, 2, 0, 0, 1, []byte{0, 0}, []byte{10, 20, 30})
	for _, tc := range []struct {
		name    string
		chunks  []byte
		variant string
		pixel   color.NRGBA
	}{
		{"selected", os4ARGBFixture(os4SelectedZlib, false), "argb", color.NRGBA{0xaf, 9, 8, 0x7f}},
		{"GlowIcon", legacy, "glowicon", color.NRGBA{10, 20, 30, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := colorIconFixture(true, nil, glowForm(face, os4ARGBFixture(bad, false), tc.chunks))
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["variant"] != tc.variant || len(img.Warnings) == 0 || img.At(0, 0) != tc.pixel {
				t.Fatalf("fallback = %v, %v, pixel %v", img.Meta, img.Warnings, img.At(0, 0))
			}
		})
	}
}

func TestOS4ARGBExportIncludesClassicFallback(t *testing.T) {
	src := image.NewNRGBA(image.Rect(5, 7, 7, 8))
	src.SetNRGBA(5, 7, color.NRGBA{23, 45, 67, 90})
	src.SetNRGBA(6, 7, color.NRGBA{7, 9, 11, 0})
	info, err := picsetgo.ExportFormatByExtension(".info")
	if err != nil || info.Format != "amigaicon" || !info.SupportsPartialAlpha {
		t.Fatalf("export registration = %+v, %v", info, err)
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, info.Format, nil)
	if err != nil {
		t.Fatal(err)
	}
	tail, err := readIconTail(data)
	if err != nil || tail.imageEnd <= 78 || tail.end <= 78 || !bytes.HasPrefix(data[tail.end:], []byte("FORM")) {
		t.Fatalf("DiskObject export tail = %+v, %v", tail, err)
	}
	classic, err := (Decoder{}).Decode(data[:tail.end])
	if err != nil || classic.Bounds().Size() != src.Bounds().Size() {
		t.Fatalf("classic fallback = %v, %v", classic, err)
	}
	decoded, err := (Decoder{}).Decode(data)
	if err != nil || decoded.Meta["variant"] != "argb" || !bytes.Equal(decoded.Image.(*image.NRGBA).Pix, src.Pix) {
		t.Fatalf("ARGB round trip differs, error %v", err)
	}
}
