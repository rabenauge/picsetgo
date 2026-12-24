package stdimage_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"os"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo/formats/bmp"
	"github.com/rabenauge/picsetgo/formats/dds"
	"github.com/rabenauge/picsetgo/formats/farbfeld"
	"github.com/rabenauge/picsetgo/formats/iff"
	"github.com/rabenauge/picsetgo/formats/netpbm"
	"github.com/rabenauge/picsetgo/formats/qoi"
	"github.com/rabenauge/picsetgo/formats/tim"
	"github.com/rabenauge/picsetgo/formats/tim2"
)

type configCase struct {
	name   string
	data   []byte
	header int
	decode func(io.Reader) (image.Image, error)
	config func(io.Reader) (image.Config, error)
}

func sampleCases() []configCase {
	ff := append([]byte("farbfeld"), make([]byte, 16)...)
	binary.BigEndian.PutUint32(ff[8:], 1)
	binary.BigEndian.PutUint32(ff[12:], 1)
	binary.BigEndian.PutUint16(ff[16:], 0x1234)
	binary.BigEndian.PutUint16(ff[22:], 0xcdef)
	q := append([]byte("qoif"), make([]byte, 10)...)
	binary.BigEndian.PutUint32(q[4:], 1)
	binary.BigEndian.PutUint32(q[8:], 1)
	q[12] = 4
	q = append(q, 0xff, 90, 60, 30, 128, 0, 0, 0, 0, 0, 0, 0, 1)
	b := make([]byte, 58)
	copy(b, "BM")
	binary.LittleEndian.PutUint32(b[2:], 58)
	binary.LittleEndian.PutUint32(b[10:], 54)
	binary.LittleEndian.PutUint32(b[14:], 40)
	binary.LittleEndian.PutUint32(b[18:], 1)
	binary.LittleEndian.PutUint32(b[22:], 1)
	binary.LittleEndian.PutUint16(b[26:], 1)
	binary.LittleEndian.PutUint16(b[28:], 24)
	b[54] = 11
	b[55] = 22
	b[56] = 33
	d := make([]byte, 132)
	copy(d, "DDS ")
	binary.LittleEndian.PutUint32(d[4:], 124)
	binary.LittleEndian.PutUint32(d[12:], 1)
	binary.LittleEndian.PutUint32(d[16:], 1)
	binary.LittleEndian.PutUint32(d[76:], 32)
	binary.LittleEndian.PutUint32(d[80:], 0x40)
	binary.LittleEndian.PutUint32(d[88:], 32)
	binary.LittleEndian.PutUint32(d[92:], 0xff0000)
	binary.LittleEndian.PutUint32(d[96:], 0xff00)
	binary.LittleEndian.PutUint32(d[100:], 0xff)
	d[128] = 11
	d[129] = 22
	d[130] = 33
	tm := []byte{0x10, 0, 0, 0, 2, 0, 0, 0, 16, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1, 0, 0x1f, 0, 0xe0, 3}
	t2 := make([]byte, 80)
	copy(t2, "TIM2")
	t2[4] = 4
	t2[6] = 1
	binary.LittleEndian.PutUint32(t2[16:], 64)
	binary.LittleEndian.PutUint32(t2[24:], 16)
	binary.LittleEndian.PutUint16(t2[28:], 48)
	t2[33] = 1
	t2[35] = 3
	t2[36] = 1
	t2[38] = 1
	copy(t2[64:], []byte{90, 60, 30, 64})
	cases := []configCase{
		{"farbfeld", ff, 16, farbfeld.Decode, farbfeld.DecodeConfig},
		{"qoi", q, 14, qoi.Decode, qoi.DecodeConfig},
		{"bmp", b, 54, bmp.Decode, bmp.DecodeConfig},
		{"dds", d, 128, dds.Decode, dds.DecodeConfig},
		{"tim", tm, 20, tim.Decode, tim.DecodeConfig},
		{"tim2", t2, 64, tim2.Decode, tim2.DecodeConfig},
	}
	for _, s := range []string{"P1\n1 1\n0", "P2\n1 1\n255\n128", "P3\n1 1\n255\n90 60 30", "P4\n1 1\n\x80", "P5\n1 1\n255\n\x80", "P6\n1 1\n255\n\x5a\x3c\x1e", "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 4\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n\x5a\x3c\x1e\x80"} {
		cases = append(cases, configCase{s[:2], []byte(s), 0, netpbm.Decode, netpbm.DecodeConfig})
	}
	return cases
}

func TestConfigMatchesDecodedImage(t *testing.T) {
	for _, tc := range sampleCases() {
		t.Run(tc.name, func(t *testing.T) {
			img, err := tc.decode(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := tc.config(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Width != img.Bounds().Dx() || cfg.Height != img.Bounds().Dy() || !reflect.DeepEqual(cfg.ColorModel, img.ColorModel()) {
				t.Fatalf("config=%+v model=%T, image bounds=%v model=%T", cfg, cfg.ColorModel, img.Bounds(), img.ColorModel())
			}
			if tc.header > 0 {
				cfg, err = tc.config(bytes.NewReader(tc.data[:tc.header]))
				if err != nil || cfg.Width != img.Bounds().Dx() {
					t.Fatalf("config without raster=%+v,%v", cfg, err)
				}
				for n := 0; n < tc.header; n++ {
					if _, err := tc.config(bytes.NewReader(tc.data[:n])); err == nil {
						t.Fatalf("truncated header accepted at %d bytes", n)
					}
				}
			}
			if _, err := tc.config(nil); err == nil {
				t.Fatal("nil reader accepted")
			}
		})
	}
}

func TestIFFConfigMatchesAllFixtureModes(t *testing.T) {
	for _, name := range []string{"ilbm_1plane_checker.iff", "ilbm_5plane_32color_uncompressed.iff", "ilbm_5plane_32color_byterun1.iff", "ilbm_ehb_6plane.iff", "ilbm_ham6_gradient.iff", "ilbm_ham8_aga_gradient.iff", "ilbm_4plane_with_crng_chunk.iff", "anim5_transparent.iff", "anim5_opaque.iff"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("../../testimgs/iff/" + name)
			if err != nil {
				t.Fatal(err)
			}
			img, err := iff.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := iff.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Width != img.Bounds().Dx() || cfg.Height != img.Bounds().Dy() || !reflect.DeepEqual(cfg.ColorModel, img.ColorModel()) {
				t.Fatalf("config=%+v model=%T, image bounds=%v model=%T", cfg, cfg.ColorModel, img.Bounds(), img.ColorModel())
			}
		})
	}
}

func TestIFFConfigWithoutBody(t *testing.T) {
	data := make([]byte, 40)
	copy(data, "FORM")
	binary.BigEndian.PutUint32(data[4:], 32)
	copy(data[8:], "ILBMBMHD")
	binary.BigEndian.PutUint32(data[16:], 20)
	binary.BigEndian.PutUint16(data[20:], 2)
	binary.BigEndian.PutUint16(data[22:], 1)
	data[28] = 1
	cfg, err := iff.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 2 || cfg.Height != 1 {
		t.Fatalf("header-only config=%+v,%v", cfg, err)
	}
	if _, ok := cfg.ColorModel.(color.Palette); !ok {
		t.Fatalf("model=%T", cfg.ColorModel)
	}
}

func TestConfigRejectsOversizedDimensions(t *testing.T) {
	for _, tc := range sampleCases() {
		switch tc.name {
		case "farbfeld":
			binary.BigEndian.PutUint32(tc.data[8:], 100000001)
		case "qoi":
			binary.BigEndian.PutUint32(tc.data[4:], 100000001)
		case "bmp":
			binary.LittleEndian.PutUint32(tc.data[18:], 100000001)
		case "dds":
			binary.LittleEndian.PutUint32(tc.data[16:], 100000001)
		default:
			continue
		}
		if _, err := tc.config(bytes.NewReader(tc.data)); err == nil {
			t.Fatalf("%s oversized config accepted", tc.name)
		}
	}
}

func TestStdImageNetPBMPFM(t *testing.T) {
	for _, name := range []string{"gray-le.pfm", "rgb-be.pfm"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("../../testimgs/netpbm/" + name)
			if err != nil {
				t.Fatal(err)
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || format != "netpbm" || cfg.Width != 1 || cfg.Height != 2 || cfg.ColorModel != color.NRGBAModel {
				t.Fatalf("image.DecodeConfig = %+v, %q, %v", cfg, format, err)
			}
			img, format, err := image.Decode(bytes.NewReader(data))
			if err != nil || format != "netpbm" || img.Bounds().Size() != image.Pt(1, 2) {
				t.Fatalf("image.Decode = %v, %q, %v", img, format, err)
			}
		})
	}
}

func TestStdImageNetPBMPHM(t *testing.T) {
	for _, data := range []string{"PH\n1 1\n-1\n\x00\x3c\x00\x00\x00\x00", "Ph\n1 1\n1\n\x3c\x00"} {
		cfg, format, err := image.DecodeConfig(bytes.NewBufferString(data))
		if err != nil || format != "netpbm" || cfg.Width != 1 || cfg.Height != 1 || cfg.ColorModel != color.NRGBAModel {
			t.Fatalf("config %+v %q %v", cfg, format, err)
		}
		img, format, err := image.Decode(bytes.NewBufferString(data))
		if err != nil || format != "netpbm" || img.Bounds().Size() != image.Pt(1, 1) {
			t.Fatalf("decode %v %q %v", img, format, err)
		}
	}
}
