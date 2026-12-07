package stdimage_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo/formats/netpbm"
)

func TestConfigLeavesFixedFormatRasterUnread(t *testing.T) {
	for _, tc := range sampleCases() {
		if tc.header == 0 {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			r := bytes.NewBuffer(tc.data)
			cfg, err := tc.config(iotest.OneByteReader(r))
			if err != nil || cfg.Width == 0 || cfg.Height == 0 {
				t.Fatalf("DecodeConfig = %+v, %v", cfg, err)
			}
			if !bytes.Equal(r.Bytes(), tc.data[tc.header:]) {
				t.Fatalf("DecodeConfig consumed raster bytes: %d remaining, want %d", r.Len(), len(tc.data)-tc.header)
			}
		})
	}
}

type configErrorReader struct{ err error }

func (r configErrorReader) Read([]byte) (int, error) { return 0, r.err }

func TestConfigPreservesReadErrors(t *testing.T) {
	cause := errors.New("header stream failed")
	for _, tc := range sampleCases() {
		t.Run(tc.name, func(t *testing.T) {
			prefixes := []int{0, 2}
			if tc.header > 0 {
				prefixes = append(prefixes, tc.header-1)
			}
			for _, size := range prefixes {
				r := io.MultiReader(bytes.NewReader(tc.data[:size]), configErrorReader{cause})
				cfg, err := tc.config(r)
				if !errors.Is(err, cause) || cfg.ColorModel != nil || cfg.Width != 0 || cfg.Height != 0 {
					t.Fatalf("DecodeConfig after %d bytes = %+v, %v; want original read error", size, cfg, err)
				}
			}
		})
	}
}

func TestConfigRejectsInvalidFixedHeaders(t *testing.T) {
	byteAt := func(offset int, value byte) func([]byte) {
		return func(b []byte) { b[offset] = value }
	}
	le16 := func(offset int, value uint16) func([]byte) {
		return func(b []byte) { binary.LittleEndian.PutUint16(b[offset:], value) }
	}
	le32 := func(offset int, value uint32) func([]byte) {
		return func(b []byte) { binary.LittleEndian.PutUint32(b[offset:], value) }
	}
	be32 := func(offset int, value uint32) func([]byte) {
		return func(b []byte) { binary.BigEndian.PutUint32(b[offset:], value) }
	}
	for _, tc := range []struct {
		name   string
		format string
		edit   func([]byte)
	}{
		{"BMP offset before DIB", "bmp", le32(10, 14)},
		{"BMP zero offset", "bmp", le32(10, 0)},
		{"QOI no channels", "qoi", byteAt(12, 0)},
		{"QOI two channels", "qoi", byteAt(12, 2)},
		{"QOI five channels", "qoi", byteAt(12, 5)},
		{"QOI invalid colorspace", "qoi", byteAt(13, 2)},
		{"QOI zero width", "qoi", be32(4, 0)},
		{"QOI zero height", "qoi", be32(8, 0)},
		{"Farbfeld zero width", "farbfeld", be32(8, 0)},
		{"Farbfeld zero height", "farbfeld", be32(12, 0)},
		{"Farbfeld raster exceeds byte limit", "farbfeld", be32(8, 80000000)},
		{"DDS invalid header size", "dds", le32(4, 123)},
		{"DDS invalid pixel format size", "dds", le32(76, 31)},
		{"DDS unsupported compression", "dds", le32(80, 4)},
		{"DDS missing RGB flag", "dds", le32(80, 0)},
		{"DDS unsupported depth", "dds", le32(88, 16)},
		{"DDS missing red mask", "dds", le32(92, 0)},
		{"DDS missing green mask", "dds", le32(96, 0)},
		{"DDS missing blue mask", "dds", le32(100, 0)},
		{"DDS total pitch exceeds byte limit", "dds", func(b []byte) {
			binary.LittleEndian.PutUint32(b[8:], 8)
			binary.LittleEndian.PutUint32(b[12:], 2)
			binary.LittleEndian.PutUint32(b[20:], 300000000)
		}},
		{"TIM missing palette", "tim", le32(4, 0)},
		{"TIM unsupported pixel mode", "tim", le32(4, 4)},
		{"TIM undersized block", "tim", le32(8, 12)},
		{"TIM oversized block", "tim", le32(8, 20)},
		{"TIM zero width", "tim", le16(16, 0)},
		{"TIM zero height", "tim", le16(18, 0)},
		{"TIM2 unsupported version", "tim2", byteAt(4, 3)},
		{"TIM2 invalid alignment", "tim2", byteAt(5, 2)},
		{"TIM2 no pictures", "tim2", le16(6, 0)},
		{"TIM2 inconsistent total size", "tim2", le32(16, 63)},
		{"TIM2 short picture header", "tim2", le16(28, 47)},
		{"TIM2 unaligned raster", "tim2", le32(24, 15)},
		{"TIM2 invalid pixel type", "tim2", byteAt(35, 0)},
		{"TIM2 zero width", "tim2", le16(36, 0)},
		{"TIM2 zero height", "tim2", le16(38, 0)},
		{"TIM2 direct color with palette entries", "tim2", le16(30, 16)},
		{"TIM2 direct color with palette type", "tim2", byteAt(34, 3)},
		{"TIM2 indexed color without palette", "tim2", byteAt(35, 4)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, sample := range sampleCases() {
				if sample.name != tc.format {
					continue
				}
				tc.edit(sample.data)
				if cfg, err := sample.config(bytes.NewReader(sample.data)); err == nil || cfg.ColorModel != nil || cfg.Width != 0 || cfg.Height != 0 {
					t.Fatalf("invalid header returned config %+v, error %v", cfg, err)
				}
				return
			}
			t.Fatalf("missing fixture for %q", tc.format)
		})
	}
	for _, tc := range sampleCases() {
		if tc.header == 0 {
			continue
		}
		t.Run(tc.name+" invalid signature", func(t *testing.T) {
			tc.data[0] ^= 0xff
			if _, err := tc.config(bytes.NewReader(tc.data)); err == nil {
				t.Fatal("invalid signature accepted")
			}
		})
	}
}

func TestNetPBMConfigRejectsMalformedHeaders(t *testing.T) {
	for _, tc := range []struct{ name, header string }{
		{"unknown magic", "P8\n1 1\n"},
		{"missing magic separator", "P61 1\n255\n"},
		{"missing width", "P6\n"},
		{"missing height", "P6\n1 "},
		{"missing maxval", "P6\n1 1\n"},
		{"unterminated comment", "P6\n# comment"},
		{"invalid width", "P6\n1x 1\n255\n"},
		{"fractional height", "P6\n1 1.5\n255\n"},
		{"invalid maxval", "P6\n1 1\n255x\n"},
		{"zero width", "P6\n0 1\n255\n"},
		{"negative height", "P6\n1 -1\n255\n"},
		{"zero maxval", "P6\n1 1\n0\n"},
		{"oversized maxval", "P3\n1 1\n65536\n"},
		{"overlong numeric token", "P6\n" + strings.Repeat("1", 65) + " 1\n255\n"},
		{"PAM missing terminator", "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\n"},
		{"PAM malformed line", "P7\nWIDTH\nENDHDR\n"},
		{"PAM missing width", "P7\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\nENDHDR\n"},
		{"PAM missing height", "P7\nWIDTH 1\nDEPTH 3\nMAXVAL 255\nENDHDR\n"},
		{"PAM missing depth", "P7\nWIDTH 1\nHEIGHT 1\nMAXVAL 255\nENDHDR\n"},
		{"PAM missing maxval", "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nENDHDR\n"},
		{"PAM tuple conflicts with depth", "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\nTUPLTYPE RGB_ALPHA\nENDHDR\n"},
		{"PAM black and white maxval", "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 1\nMAXVAL 255\nTUPLTYPE BLACKANDWHITE\nENDHDR\n"},
		{"PAM raster exceeds byte limit", "P7\nWIDTH 80000000\nHEIGHT 1\nDEPTH 4\nMAXVAL 65535\nENDHDR\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if cfg, err := netpbm.DecodeConfig(strings.NewReader(tc.header)); err == nil || cfg.ColorModel != nil || cfg.Width != 0 || cfg.Height != 0 {
				t.Fatalf("invalid header returned config %+v, error %v", cfg, err)
			}
		})
	}
	for _, key := range []string{"WIDTH", "HEIGHT", "DEPTH", "MAXVAL"} {
		t.Run("PAM duplicate "+key, func(t *testing.T) {
			header := "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\n" + key + " 1\nENDHDR\n"
			if _, err := netpbm.DecodeConfig(strings.NewReader(header)); err == nil {
				t.Fatal("duplicate numeric field accepted")
			}
		})
	}
}

func TestNetPBMConfigWithoutRaster(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
		model  color.Model
	}{
		{"PBM", "P1\n2 3\n", color.GrayModel},
		{"PGM", "P2\n# comment\n2 3\n65535", color.GrayModel},
		{"PPM", "P6\n2 3\n255\n", color.RGBAModel},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := netpbm.DecodeConfig(iotest.OneByteReader(strings.NewReader(tc.header)))
			want := image.Config{ColorModel: tc.model, Width: 2, Height: 3}
			if err != nil || cfg != want {
				t.Fatalf("DecodeConfig = %+v, %v; want %+v", cfg, err, want)
			}
		})
	}
}
