package pvr

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/openexr"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

func pvr3Sample(order binary.ByteOrder, id uint64, w, h int, metadata, pixels []byte) []byte {
	b := make([]byte, 52)
	order.PutUint32(b, 0x03525650)
	order.PutUint64(b[8:], id)
	for off, v := range map[int]int{24: h, 28: w, 32: 1, 36: 1, 40: 1, 44: 1, 48: len(metadata)} {
		order.PutUint32(b[off:], uint32(v))
	}
	return append(append(b, metadata...), pixels...)
}

func TestPowerVRSurface(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		meta := make([]byte, 15)
		order.PutUint32(meta, 0x03525650)
		order.PutUint32(meta[4:], 3)
		order.PutUint32(meta[8:], 3)
		meta[13] = 2
		data := pvr3Sample(order, 0x0808080861626772, 1, 2, meta, []byte{9, 8, 7, 255, 1, 2, 3, 200})
		cfg, err := DecodeConfig(bytes.NewReader(data[:52]))
		if err != nil || cfg.Height != 2 {
			t.Fatalf("config %v %v", cfg, err)
		}
		img, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != (color.NRGBA{1, 2, 3, 200}) {
			t.Error(got)
		}
		for _, n := range []int{51, 65, len(data) - 1} {
			if _, err := (Decoder{}).Decode(data[:n]); err == nil {
				t.Error("accepted truncated surface", n)
			}
		}
	}
}

func TestPowerVRBlocks(t *testing.T) {
	for _, v := range []struct {
		id   uint64
		w, h int
		data []byte
		want color.NRGBA
	}{
		{7, 3, 2, []byte{0, 248, 0, 0, 0, 0, 0, 0}, color.NRGBA{R: 255, A: 255}},
		{0, 16, 8, bytes.Repeat([]byte{0, 0, 0, 0, 0, 252, 31, 128}, 4), color.NRGBA{R: 255, A: 255}},
		{3, 8, 8, bytes.Repeat([]byte{170, 170, 170, 170, 1, 252, 31, 128}, 4), color.NRGBA{R: 127, B: 127}},
	} {
		img, err := (Decoder{}).Decode(pvr3Sample(binary.LittleEndian, v.id, v.w, v.h, nil, v.data))
		if err != nil {
			t.Fatal(err)
		}
		for y := range v.h {
			for x := range v.w {
				if got := img.At(x, y); got != v.want {
					t.Fatalf("%d (%d,%d) = %v want %v", v.id, x, y, got, v.want)
				}
			}
		}
	}
}

func TestPowerBC6H(t *testing.T) {
	// Compressed blocks and independent binary16 reference samples from the
	// bcdec vectors in formats/dds/testdata/bptc-bcdec.json.
	for _, tc := range []struct {
		order       binary.ByteOrder
		channelType uint32
		name, block string
		first, next [3]uint16
	}{
		{binary.LittleEndian, 13, "BC6H_UF16", "038000c0fb5f427c1132547698badcfe", [3]uint16{0, 0x002e, 0x3a2f}, [3]uint16{0x07c0, 0x042f, 0x3c4e}},
		{binary.BigEndian, 12, "BC6H_SF16", "83d000f8e5eb7fc81032547698badcfe", [3]uint16{0xdc27, 0x005d, 0xbf17}, [3]uint16{0xd0a2, 0x0051, 0xb515}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			block, err := hex.DecodeString(tc.block)
			if err != nil {
				t.Fatal(err)
			}
			meta := make([]byte, 15)
			tc.order.PutUint32(meta, 0x03525650)
			tc.order.PutUint32(meta[4:], 3)
			tc.order.PutUint32(meta[8:], 3)
			meta[12], meta[13] = 1, 2
			// A non-square surface with a cropped color block at bottom right.
			data := pvr3Sample(tc.order, 14, 6, 5, meta, append(make([]byte, 48), block...))
			tc.order.PutUint32(data[20:], tc.channelType)
			cfg, err := DecodeConfig(bytes.NewReader(data[:52]))
			if err != nil || cfg.Width != 6 || cfg.Height != 5 || cfg.ColorModel != color.NRGBA64Model {
				t.Fatalf("config %v, error %v", cfg, err)
			}
			if _, err := (Decoder{}).Decode(data[:len(data)-1]); err == nil {
				t.Fatal("accepted a partial BC6H block")
			}
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			hdr, ok := img.Image.(*BC6HImage)
			if !ok || img.Meta["pixelFormat"] != tc.name || hdr.Bounds().Dx() != 6 || hdr.Bounds().Dy() != 5 {
				t.Fatalf("image %T with metadata %v", img.Image, img.Meta)
			}
			if len(hdr.Pix) != 6*5*3 || [3]uint16(hdr.Pix[:3]) != tc.next || [3]uint16(hdr.Pix[3:6]) != tc.first {
				t.Fatalf("oriented native samples = %x", hdr.Pix)
			}
			data, err = picsetgo.EncodeBytes(img, "openexr", nil)
			if err != nil {
				t.Fatal(err)
			}
			exported, err := (openexr.Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			r, g, b, a := exported.Image.(*openexr.FloatImage).RGBAFloat32At(0, 0)
			if a != 1 || r != texturebc.HalfToFloat32(tc.next[0]) || g != texturebc.HalfToFloat32(tc.next[1]) || b != texturebc.HalfToFloat32(tc.next[2]) {
				t.Fatalf("exported sample = %g, %g, %g, %g", r, g, b, a)
			}
		})
	}
}

func TestPowerBCIntegerNorm(t *testing.T) {
	red := []byte{0, 248, 0, 0, 0, 0, 0, 0}
	redPixel := color.NRGBA{R: 255, A: 255}
	alphaDXT3 := append(bytes.Repeat([]byte{255}, 8), red...)
	alphaDXT5 := append([]byte{255, 0, 0, 0, 0, 0, 0, 0}, red...)
	channel := []byte{0x81, 0, 0, 0, 0, 0, 0, 0}
	dual := append(bytes.Clone(channel), 0x7f, 0, 0, 0, 0, 0, 0, 0)
	for _, tc := range []struct {
		id          uint64
		channelType byte
		name        string
		block       []byte
		want        color.NRGBA
	}{
		{7, 8, "DXT1", red, redPixel}, {8, 8, "DXT2", alphaDXT3, redPixel},
		{9, 8, "DXT3", alphaDXT3, redPixel}, {10, 8, "DXT4", alphaDXT5, redPixel},
		{11, 8, "DXT5", alphaDXT5, redPixel},
		{12, 8, "BC4_UNORM", channel, color.NRGBA{129, 129, 129, 255}},
		{12, 9, "BC4_SNORM", channel, color.NRGBA{0, 0, 0, 255}},
		{13, 8, "BC5_UNORM", dual, color.NRGBA{129, 127, 0, 255}},
		{13, 9, "BC5_SNORM", dual, color.NRGBA{0, 255, 0, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := pvr3Sample(binary.LittleEndian, tc.id, 1, 1, nil, tc.block)
			data[20] = tc.channelType
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["pixelFormat"] != tc.name || img.At(0, 0) != tc.want {
				t.Fatalf("metadata %v, sample %v, want %v", img.Meta, img.At(0, 0), tc.want)
			}
		})
	}
}

func TestPowerBCHeaderLimits(t *testing.T) {
	data := pvr3Sample(binary.LittleEndian, 14, 1, 1, nil, nil)
	data[16], data[20] = 1, 13
	if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
		t.Fatal("accepted sRGB-tagged BC6H as linear HDR")
	}
	for _, tc := range []struct {
		id          uint64
		channelType byte
		w, h        int
	}{
		{14, 12, 10000, 10000}, // 600 MB of native RGB samples.
		{14, 0, 1, 1}, {14, 8, 1, 1}, {7, 9, 1, 1}, {11, 9, 1, 1}, {13, 12, 1, 1},
	} {
		data := pvr3Sample(binary.LittleEndian, tc.id, tc.w, tc.h, nil, nil)
		data[20] = tc.channelType
		if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Errorf("accepted header %+v", tc)
		}
	}
}

func TestPowerMobileFormats(t *testing.T) {
	for _, tc := range []struct {
		id   uint64
		typ  byte
		size int
		name string
	}{
		{6, 0, 8, "ETC1"}, {22, 0, 8, "ETC2_RGB"}, {23, 0, 16, "ETC2_RGBA"}, {24, 0, 8, "ETC2_RGB_A1"},
		{25, 4, 8, "EAC_R11"}, {25, 5, 8, "EAC_R11_SNORM"}, {26, 4, 16, "EAC_RG11"}, {26, 5, 16, "EAC_RG11_SNORM"},
		{27, 0, 16, "ASTC_4x4"}, {40, 0, 16, "ASTC_12x12"},
	} {
		block := make([]byte, tc.size)
		if tc.id >= 27 {
			copy(block, []byte{0xfc, 0xfd, 255, 255, 255, 255, 255, 255, 255, 255, 0, 0, 0, 0, 255, 255})
		}
		b := pvr3Sample(binary.LittleEndian, tc.id, 1, 1, nil, block)
		b[20] = tc.typ
		img, err := (Decoder{}).Decode(b)
		if err != nil {
			t.Fatal(tc, err)
		}
		if img.Meta["pixelFormat"] != tc.name {
			t.Fatal(tc, img.Meta)
		}
		if tc.id >= 27 && img.At(0, 0) != (color.NRGBA{R: 255, A: 255}) {
			t.Fatal(img.At(0, 0))
		}
		if _, err := (Decoder{}).Decode(b[:len(b)-1]); err == nil {
			t.Fatal("accepted truncated", tc)
		}
	}
	b := legacySample(binary.LittleEndian, 1, 1, 0x36, 4, 0, [4]uint32{}, make([]byte, 8))
	img, err := decodeLegacy(b)
	if err != nil || img.At(0, 0) != (color.NRGBA{2, 2, 2, 255}) {
		t.Fatal(img, err)
	}
}
