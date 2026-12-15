package all_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func testProfile(space, name string, size int) []byte {
	b := make([]byte, max(256, size))
	put := binary.BigEndian.PutUint32
	put(b, uint32(len(b)))
	b[8] = 2
	copy(b[12:], "mntr"+space+"XYZ ")
	copy(b[36:], "acsp")
	put(b[128:], 1)
	copy(b[132:], "desc")
	put(b[136:], 144)
	put(b[140:], uint32(91+len(name)))
	copy(b[144:], "desc")
	put(b[152:], uint32(len(name)+1))
	copy(b[156:], name)
	return b
}

func TestICCEditing(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	var j, p bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&p, img); err != nil {
		t.Fatal(err)
	}
	webp, _ := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAkAAEAdQhpLVpWOBiOh/AAA=")
	for _, tc := range []struct {
		format, space, file string
		data                []byte
	}{
		{"jpeg", "RGB ", "", j.Bytes()}, {"png", "RGB ", "", p.Bytes()}, {"webp", "RGB ", "", webp},
		{"avif", "RGB ", "../../internal/heif/testdata/opaque.avif", nil},
		{"heic", "RGB ", "../../internal/heif/testdata/alpha.heic", nil},
		{"psd", "RGB ", "../../testimgs/psd/swatches.psd", nil},
		{"tiff", "GRAY", "../tiff/testdata/classic-le.tif", nil},
		{"tiff", "GRAY", "../tiff/testdata/big-be.tif", nil},
		{"jpegxr", "GRAY", "../../formats/jpegxr/testdata/gray-spatial.wdp", nil},
	} {
		t.Run(tc.format, func(t *testing.T) {
			data := tc.data
			if tc.file != "" {
				var err error
				data, err = os.ReadFile(tc.file)
				if err != nil {
					t.Fatal(err)
				}
			}
			original := data
			caps, err := r.Capabilities(tc.format)
			if err != nil || !caps.CanWriteICC {
				t.Fatal(err)
			}
			for i, name := range []string{"First", "Replacement", ""} {
				var out bytes.Buffer
				profile := testProfile(tc.space, name, 150000-i*74000)
				if name != "" {
					err = r.SetICCProfile(t.Context(), tc.format, bytes.NewReader(data), &out, profile)
				} else {
					err = r.RemoveICCProfile(t.Context(), tc.format, bytes.NewReader(data), &out)
				}
				if err != nil {
					t.Fatal(err)
				}
				data = out.Bytes()
				m, err := r.Read(t.Context(), tc.format, bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				c := m.Color
				if name == "" {
					if c != nil && len(c.ICCProfile) != 0 {
						t.Fatal("ICC still present")
					}
					continue
				}
				if c == nil || !bytes.Equal(c.ICCProfile, profile) || c.ICCProfileName != name || c.RenderingIntent == nil || *c.RenderingIntent != 0 {
					t.Fatal("profile lost or incorrectly decoded")
				}
			}
			if (tc.format == "jpeg" || tc.format == "png" || tc.format == "psd") && !bytes.Equal(data, original) {
				t.Fatal("unrelated bytes changed")
			}
		})
	}
	for _, bad := range [][]byte{nil, {}, make([]byte, 132), testProfile("GRAY", "Gray", 256), testProfile("RGB ", "Test", 256)[:154]} {
		var out bytes.Buffer
		if err := r.SetICCProfile(t.Context(), "png", bytes.NewReader(p.Bytes()), &out, bad); !errors.Is(err, metadata.ErrInvalidPatch) || out.Len() != 0 {
			t.Fatalf("invalid assignment: %v", err)
		}
	}
}

func TestColorProjection(t *testing.T) {
	profile := testProfile("RGB ", "profile", 256)
	copy(profile[144:], "mluc")
	for i, v := range []uint32{1, 12, 0x64654445, 4, 28} {
		binary.BigEndian.PutUint32(profile[152+4*i:], v)
	}
	copy(profile[172:], []byte{0, 'G', 0, 0xfc})
	m := (&metadata.Metadata{Native: []metadata.NativeBlock{{Standard: "ICC", Data: profile}}}).WithDetails().WithDetails()
	if m.Color == nil || m.Color.ICCProfileName != "Gü" {
		t.Fatal("localized ICC description not decoded")
	}
	m = &metadata.Metadata{Texture: &metadata.TextureMetadata{SRGB: true}}
	c := m.WithDetails().Color
	if c == nil || c.TransferFunction != "sRGB" || c.WhitePoint == nil || c.WhitePoint.X != 0.3127 || c.Chromaticities.Red.X != 0.64 {
		t.Fatal(c)
	}
}

func TestKTXColorEncoding(t *testing.T) {
	b, err := os.ReadFile("../../formats/ktx2/testdata/uastc-rgba.ktx2")
	if err != nil {
		t.Fatal(err)
	}
	dfd := binary.LittleEndian.Uint32(b[48:])
	b[dfd+13], b[dfd+14] = 4, 10
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	m, err := r.Read(t.Context(), "ktx2", bytes.NewReader(b))
	if err != nil || m.Color == nil || m.Color.TransferFunction != "PQ" || m.Color.ColorPrimaries != "BT.2020" {
		t.Fatal(m, err)
	}
}

func TestProfileValidation(t *testing.T) {
	for _, i := range []int{0, 8, 12, 16, 20, 36, 64, 128, 136, 140} {
		b := testProfile("RGB ", "test", 256)
		binary.BigEndian.PutUint32(b[i:], 0xffffffff)
		if err := metadata.ValidateICCProfile(b, "RGB"); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("accepted corrupt header/tag at %d", i)
		}
	}
}

func TestStoredSampleTypes(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		want metadata.SampleType
		hdr  bool
	}{
		{"../../formats/jpegxr/testdata/grayhalf.jxr", metadata.SampleHalfFloat, true},
		{"../../formats/jpegxr/testdata/rgbfloat96.jxr", metadata.SampleFloat, true},
		{"../../formats/jpegxr/testdata/gray-spatial.wdp", metadata.SampleInteger, false},
		{"../../formats/jpegxl/testdata/gray16.jxl", metadata.SampleInteger, false},
		{"../../testimgs/psd/swatches.psd", metadata.SampleInteger, false},
		{"../tiff/testdata/classic-le.tif", metadata.SampleInteger, false},
	} {
		m, err := r.ReadFile(t.Context(), "", tc.path)
		if err != nil {
			t.Fatal(err)
		}
		if m.HDR == nil || m.HDR.SampleType != tc.want || (m.HDR.IsHDR != nil && *m.HDR.IsHDR) != tc.hdr {
			t.Errorf("%s: %+v", tc.path, m.HDR)
		}
	}
}
