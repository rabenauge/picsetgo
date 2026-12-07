package vtf_test

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"fmt"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo/formats/vtf"

	"github.com/klauspost/compress/zstd"
)

func TestEnginePixelFormats(t *testing.T) {
	// BC6H/7 samples use the independent bcdec vectors from the DDS tests.
	for _, tc := range []struct {
		version, format uint32
		block           string
		pixel           color.NRGBA
		half            [3]uint16
	}{
		{5, 66, "038000c0fb5f427c1132547698badcfe", color.NRGBA{}, [3]uint16{0, 0x002e, 0x3a2f}},
		{5, 67, "40833e917513007f1132547698badcfe", color.NRGBA{12, 18, 220, 0}, [3]uint16{}},
		{6, 69, "96", color.NRGBA{150, 0, 0, 255}, [3]uint16{}},
		{6, 70, "40833e917513007f1132547698badcfe", color.NRGBA{12, 18, 220, 0}, [3]uint16{}},
		{6, 71, "83d000f8e5eb7fc81032547698badcfe", color.NRGBA{}, [3]uint16{0xdc27, 0x005d, 0xbf17}},
		{6, 72, "038000c0fb5f427c1132547698badcfe", color.NRGBA{}, [3]uint16{0, 0x002e, 0x3a2f}},
		{6, 73, "d2500800000000002d0d080000000000", color.NRGBA{210, 45, 0, 255}, [3]uint16{}},
		{6, 74, "d250080000000000", color.NRGBA{210, 210, 210, 255}, [3]uint16{}},
	} {
		t.Run(fmt.Sprint(tc.format), func(t *testing.T) {
			block, err := hex.DecodeString(tc.block)
			if err != nil {
				t.Fatal(err)
			}
			data := header(tc.version, tc.format, 1, 1, 1, 1)
			data[80], data[84] = 0x30, 88
			cfg, err := vtf.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			img, err := (vtf.Decoder{}).Decode(append(data, block...))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.ColorModel != img.ColorModel() {
				t.Fatal("config/image color model mismatch")
			}
			if tc.half != ([3]uint16{}) {
				hdr, ok := img.Image.(*vtf.FloatImage)
				if !ok || [3]uint16(hdr.Pix) != tc.half {
					t.Fatalf("native sample = %+v, want %x", img.Image, tc.half)
				}
			} else if img.At(0, 0) != tc.pixel {
				t.Errorf("pixel = %v, want %v", img.At(0, 0), tc.pixel)
			}
		})
	}
}

func strataFile(t *testing.T, method uint16, auxFirst bool, base []byte) []byte {
	t.Helper()
	data := header(6, 5, 4, 2, 2, 2)
	le.PutUint16(data[24:], 2)
	le.PutUint16(data[63:], 2)
	data[80] = 0x30
	copy(data[88:], "AXC")
	var payload []byte
	aux := le.AppendUint32(nil, 4+4*4)
	aux = le.AppendUint16(aux, 9)
	aux = le.AppendUint16(aux, method)
	// One stream per mip/frame/face, with all depth slices together.
	for _, raw := range [][]byte{{1, 2}, {3, 4}, base, bytes.Repeat([]byte{199}, 16)} {
		var packed bytes.Buffer
		if method == 93 {
			enc, err := zstd.NewWriter(&packed, zstd.WithEncoderConcurrency(1))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := enc.Write(raw); err != nil {
				t.Fatal(err)
			}
			if err := enc.Close(); err != nil {
				t.Fatal(err)
			}
		} else {
			enc := zlib.NewWriter(&packed)
			if _, err := enc.Write(raw); err != nil {
				t.Fatal(err)
			}
			if err := enc.Close(); err != nil {
				t.Fatal(err)
			}
		}
		payload = append(payload, packed.Bytes()...)
		aux = le.AppendUint32(aux, uint32(packed.Len()))
	}
	if auxFirst {
		le.PutUint32(data[92:], uint32(len(data)))
		data = append(data, aux...)
		le.PutUint32(data[84:], uint32(len(data)))
		return append(data, payload...)
	}
	le.PutUint32(data[84:], uint32(len(data)))
	data = append(data, payload...)
	le.PutUint32(data[92:], uint32(len(data)))
	return append(data, aux...)
}

func TestStrataCompressedSurfaces(t *testing.T) {
	base := []byte{0, 1, 2, 3, 4, 5, 6, 37, 8, 9, 10, 11, 12, 13, 14, 15}
	for _, method := range []uint16{0, 8, 93} {
		for _, first := range []bool{false, true} {
			data := strataFile(t, method, first, base)
			if _, err := vtf.DecodeConfig(bytes.NewBuffer(data[:96])); err != nil {
				t.Fatal(err)
			}
			img, err := vtf.Decode(bytes.NewBuffer(data))
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(3, 1); got != (color.NRGBA{37, 37, 37, 255}) {
				t.Fatalf("method %d, auxFirst %v: got %v", method, first, got)
			}
		}
	}
}

func TestStrataRejectsInvalidCompression(t *testing.T) {
	for name, modify := range map[string]func([]byte){
		"wrong AXC size":               func(d []byte) { d[96]++ },
		"wrong method":                 func(d []byte) { d[102] = 77 },
		"chunk crosses image boundary": func(d []byte) { le.PutUint32(d[104:], 0xffffffff) },
		"missing chunk":                func(d []byte) { le.PutUint32(d[116:], 0) },
		"overlapping resources":        func(d []byte) { d[84] = 100 },
		"bad base checksum":            func(d []byte) { end := len(d) - int(le.Uint32(d[116:])); d[end-1] ^= 1 },
	} {
		t.Run(name, func(t *testing.T) {
			data := strataFile(t, 8, true, make([]byte, 16))
			modify(data)
			if _, err := (vtf.Decoder{}).Decode(data); err == nil {
				t.Fatal("accepted corrupt compressed VTF")
			}
		})
	}
	for _, n := range []int{15, 17} {
		data := strataFile(t, 93, true, make([]byte, n))
		if _, err := (vtf.Decoder{}).Decode(data); err == nil {
			t.Fatalf("accepted inflated size %d, want 16", n)
		}
	}
}

func TestConfigRejectsImageCrossingNextResource(t *testing.T) {
	data := header(5, 5, 4, 4, 1, 2)
	data[80], data[84] = 0x30, 96
	data[88], data[92] = 1, 100
	if _, err := vtf.DecodeConfig(bytes.NewReader(data)); err == nil {
		t.Fatal("image resource is too short for the base surface")
	}
}

func TestBC6HConfigRejectsOversizeNativeSamples(t *testing.T) {
	data := header(6, 72, 10000, 10000, 1, 1)
	data[80], data[84] = 0x30, 88
	if _, err := vtf.DecodeConfig(bytes.NewReader(data)); err == nil {
		t.Fatal("native RGB16F image exceeds 512 MiB")
	}
}
