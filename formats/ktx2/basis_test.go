package ktx2

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"strings"
	"testing"
)

func readBasisFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + ".ktx2")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Each hash covers the four complete straight RGBA rasters in largest-first
// order, extracted independently by Khronos ktx extract --transcode rgba8.
func TestBasisUniversalMipmaps(t *testing.T) {
	for _, tc := range []struct {
		name, digest string
	}{
		{"etc1s-r", "66c67f4430d30cded916c0a3d94caed2467611eadac480a14d1615b6b70880b2"},
		{"etc1s-rg", "937fc766488d8627d706a0f0535dab21aa5f1e16a0798998376228be5bd16feb"},
		{"etc1s-rgb", "89f719ab9ff6668cb49f3f991a57dd3aff2d9ee2caf983ea4059b233dab76c44"},
		{"etc1s-rgba", "73ee5d7e5977f5dae8289f968425a7c89e7906a6b4362277f7274ed411526157"},
		{"uastc-r", "448f12de35e42548763ba4bb96811dcbcf07c810e9685953c77a5fdd32c001e4"},
		{"uastc-rg", "13beff1e2c84fe96515cf81d12123d6e47eb6d0e577f8e8757e38bbdc69d7807"},
		{"uastc-rgb", "df3c91fc8e341d6c0e28bf1631b81d8c1f84eed4d1321fca8c421c4204d892eb"},
		{"uastc-rgba", "626c9398a1a67ae2aea1f6ac91a6db1dbd96295272840d7b05f7fa0d179cb8de"},
		{"uastc-rrrg", "6460b0982492115866ec08814832b553a2747b88b8f4f39f586a8a827da7da87"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := readBasisFixture(t, tc.name)
			dfdEnd := binary.LittleEndian.Uint32(data[48:]) + binary.LittleEndian.Uint32(data[52:])
			cfg, err := DecodeConfig(bytes.NewReader(data[:dfdEnd]))
			if err != nil || cfg.Width != 12 || cfg.Height != 8 || cfg.ColorModel != color.NRGBAModel {
				t.Fatalf("config = %+v, %v", cfg, err)
			}
			basisFormat := "UASTC"
			if strings.HasPrefix(tc.name, "etc1s") {
				basisFormat = "ETC1S"
			}
			hash := sha256.New()
			for level := range 4 {
				var r io.Reader = bytes.NewReader(data)
				if level%2 != 0 {
					r = struct{ io.Reader }{r} // forward-only
				}
				got, err := DecodeMipLevel(r, level)
				if err != nil {
					t.Fatalf("level %d: %v", level, err)
				}
				bounds := image.Rect(0, 0, max(1, 12>>level), max(1, 8>>level))
				if got.Bounds() != bounds || got.Meta["mipmapLevel"] != level || got.Meta["mipmapCount"] != 4 ||
					got.Meta["pixelFormat"] != basisFormat || got.Meta["vkFormat"] != "VK_FORMAT_UNDEFINED" ||
					got.Meta["sRGB"] != (strings.HasSuffix(tc.name, "-rgb") || strings.HasSuffix(tc.name, "-rgba")) {
					t.Fatalf("level %d: bounds %v, metadata %v", level, got.Bounds(), got.Meta)
				}
				hash.Write(got.Image.(*image.NRGBA).Pix)
			}
			if got := fmt.Sprintf("%x", hash.Sum(nil)); got != tc.digest {
				t.Errorf("decoded RGBA digest %s, want %s", got, tc.digest)
			}
		})
	}
}

func TestBasisOrientationSwizzle(t *testing.T) {
	for _, name := range []string{"etc1s-rg", "uastc-rrrg"} {
		t.Run(name, func(t *testing.T) {
			data := readBasisFixture(t, name)
			// Replace the writer's first 68-byte metadata entry with three
			// equally sized entries in total, preserving every physical offset.
			pos := binary.LittleEndian.Uint32(data[56:])
			keys := data[pos : pos+68]
			clear(keys)
			for _, entry := range []string{"KTXorientation\x00lu\x00", "KTXswizzle\x00gr01\x00", "writer\x00reference\x00"} {
				binary.LittleEndian.PutUint32(keys, uint32(len(entry)))
				copy(keys[4:], entry)
				keys = keys[4+(len(entry)+3)&^3:]
			}
			if len(keys) != 0 {
				t.Fatal("incorrect metadata fixture size")
			}
			got, err := DecodeMipLevel(bytes.NewReader(data), 0)
			if err != nil {
				t.Fatal(err)
			}
			want := color.NRGBA{181, 14, 0, 255}
			if name == "uastc-rrrg" {
				want = color.NRGBA{179, 10, 0, 255}
			}
			if got.At(11, 7) != want || got.Meta["swizzle"] != "gr01" || got.Meta["orientation"] != "lu" {
				t.Fatalf("pixel %v, metadata %v", got.At(11, 7), got.Meta)
			}
		})
	}
}

func TestBasisRejectsMalformedSections(t *testing.T) {
	for _, tc := range []struct {
		name, file string
		edit       func(h, dfd, sgd []byte)
	}{
		{"unsupported undefined model", "uastc-rgba", func(h, d, s []byte) { d[12] = 168 }},
		{"scheme and model disagree", "uastc-rgba", func(h, d, s []byte) { d[12] = modelETC1S }},
		{"invalid block size", "uastc-rgba", func(h, d, s []byte) { d[16] = 5 }},
		{"invalid UASTC channel", "uastc-rgba", func(h, d, s []byte) { d[31] = 11 }},
		{"invalid ETC1S channels", "etc1s-rgba", func(h, d, s []byte) { d[47] = 4 }},
		{"invalid specifier offset", "etc1s-rgba", func(h, d, s []byte) { d[44] = 32 }},
		{"invalid plane sizes", "etc1s-rgba", func(h, d, s []byte) { d[21] = 16 }},
		{"nonzero BasisLZ inflated size", "etc1s-rgba", func(h, d, s []byte) { h[96] = 32 }},
		{"global range", "etc1s-rgba", func(h, d, s []byte) { h[64]++ }},
		{"empty endpoints", "etc1s-rgba", func(h, d, s []byte) { clear(s[:2]) }},
		{"global section length", "etc1s-rgba", func(h, d, s []byte) { s[8]++ }},
		{"extended data", "etc1s-rgba", func(h, d, s []byte) { s[16] = 1 }},
		{"P-frame", "etc1s-rgba", func(h, d, s []byte) { s[20] = 2 }},
		{"missing RGB slice", "etc1s-rgba", func(h, d, s []byte) { clear(s[28:32]) }},
		{"missing alpha slice", "etc1s-rgba", func(h, d, s []byte) { clear(s[36:40]) }},
		{"overlapping slices", "etc1s-rgba", func(h, d, s []byte) { clear(s[32:36]) }},
		{"unexpected alpha slice", "etc1s-r", func(h, d, s []byte) { s[36] = 1 }},
		{"nonselected slice exceeds level", "etc1s-rgba", func(h, d, s []byte) { binary.LittleEndian.PutUint32(s[48:], 0xffffffff) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := readBasisFixture(t, tc.file)
			dfd := binary.LittleEndian.Uint32(data[48:])
			sgd := binary.LittleEndian.Uint64(data[64:])
			tc.edit(data, data[dfd:], data[sgd:])
			if _, err := DecodeMipLevel(bytes.NewReader(data), 0); err == nil {
				t.Fatal("accepted malformed Basis texture")
			}
		})
	}
}

func TestBasisLegacyPlaneSizes(t *testing.T) {
	// Older KTX2 writers cleared the bytesPlane fields when applying
	// supercompression. The descriptor samples still identify both planes.
	for _, name := range []string{"etc1s-rgba", "uastc-rgba"} {
		t.Run(name, func(t *testing.T) {
			data := readBasisFixture(t, name)
			offset := binary.LittleEndian.Uint32(data[48:])
			clear(data[offset+20 : offset+28])
			if _, err := DecodeMipLevel(bytes.NewReader(data), 0); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestUASTCDecodesBeforeReadingWholeLevel(t *testing.T) {
	// UASTC and ASTC 4x4 use the same block size. Use the fixture builder
	// to lay out two chunks, then tag the data with the UASTC descriptor.
	level := make([]byte, 65536)
	level[16] = 0x45 // reserved mode in the second block
	data := ktxFixture(157, 256, 256, 16, 0, nil, [][]byte{level}, nil)
	binary.LittleEndian.PutUint32(data[12:], 0)
	offset := binary.LittleEndian.Uint32(data[48:])
	data[offset+12] = modelUASTC
	_, err := Decode(bytes.NewBuffer(data[:len(data)-len(level)/2]))
	if err == nil || !strings.Contains(err.Error(), "UASTC block (1,0)") {
		t.Fatalf("first chunk's malformed block: %v", err)
	}
}
