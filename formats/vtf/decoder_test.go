package vtf_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/vtf"
)

var le = binary.LittleEndian

func header(minor, format uint32, w, h uint16, mips byte, resources int) []byte {
	size := 64
	if minor >= 2 {
		size = 80 + 8*resources
	}
	data := make([]byte, size)
	copy(data, "VTF\x00")
	le.PutUint32(data[4:], 7)
	le.PutUint32(data[8:], minor)
	le.PutUint32(data[12:], uint32(size))
	le.PutUint16(data[16:], w)
	le.PutUint16(data[18:], h)
	le.PutUint16(data[24:], 1)
	le.PutUint32(data[52:], format)
	data[56] = mips
	le.PutUint32(data[57:], 0xffffffff)
	if minor >= 2 {
		le.PutUint16(data[63:], 1)
	}
	if minor >= 3 {
		le.PutUint32(data[68:], uint32(resources))
	}
	return data
}

func TestPackedFormats(t *testing.T) {
	rgba := color.NRGBA{18, 52, 86, 120}
	rgb := color.NRGBA{18, 52, 86, 255}
	for _, tc := range []struct {
		format uint32
		data   []byte
		want   color.NRGBA
	}{
		{0, []byte{18, 52, 86, 120}, rgba},
		{1, []byte{120, 86, 52, 18}, rgba},
		{2, []byte{18, 52, 86}, rgb},
		{3, []byte{86, 52, 18}, rgb},
		{4, []byte{31, 0}, color.NRGBA{255, 0, 0, 255}},
		{5, []byte{34}, color.NRGBA{34, 34, 34, 255}},
		{6, []byte{34, 68}, color.NRGBA{34, 34, 34, 68}},
		{8, []byte{68}, color.NRGBA{0, 0, 0, 68}},
		{9, []byte{0, 0, 255}, color.NRGBA{}},
		{10, []byte{86, 52, 18}, rgb},
		{11, []byte{120, 18, 52, 86}, rgba},
		{12, []byte{86, 52, 18, 120}, rgba},
		{16, []byte{86, 52, 18, 0}, rgb},
		{17, []byte{31, 0}, color.NRGBA{0, 0, 255, 255}},
		{18, []byte{0, 124}, color.NRGBA{255, 0, 0, 255}},
		{19, []byte{0x56, 0x74}, color.NRGBA{68, 85, 102, 119}},
		{21, []byte{0, 124}, color.NRGBA{255, 0, 0, 0}},
	} {
		t.Run(fmt.Sprint(tc.format), func(t *testing.T) {
			data := append(header(1, tc.format, 1, 1, 1, 0), tc.data...)
			img, err := picsetgo.DecodeBySignature(data)
			if err != nil || img == nil {
				t.Fatalf("DecodeBySignature = %v, %v", img, err)
			}
			if got := img.At(0, 0); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBlockFormats(t *testing.T) {
	red := []byte{0, 0xf8, 0, 0, 0, 0, 0, 0}
	selector3 := []byte{0, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	for _, tc := range []struct {
		format uint32
		block  []byte
		want   color.NRGBA
	}{
		{13, selector3, color.NRGBA{0, 0, 0, 255}},
		{20, selector3, color.NRGBA{}},
		{14, append(bytes.Repeat([]byte{0x33}, 8), red...), color.NRGBA{255, 0, 0, 51}},
		{15, append([]byte{110, 0, 0, 0, 0, 0, 0, 0}, red...), color.NRGBA{255, 0, 0, 110}},
	} {
		data := append(header(2, tc.format, 2, 2, 1, 0), tc.block...)
		img, err := vtf.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(1, 1); got != tc.want {
			t.Errorf("format %d: got %v, want %v", tc.format, got, tc.want)
		}
	}
}

func TestThumbnailMipFramesAndSlices(t *testing.T) {
	data := header(2, 5, 4, 2, 3, 0)
	le.PutUint16(data[24:], 2)
	le.PutUint16(data[63:], 4)
	le.PutUint32(data[57:], 13)
	data[61], data[62] = 4, 2
	// Thumbnail (8), level 2 (1x1x1 times 2 frames), level 1 (2x1x2 times 2).
	data = append(data, make([]byte, 8+2+8)...)
	base := len(data)
	data = append(data, make([]byte, 4*2*4*2)...)
	data[base+7] = 77
	img, err := picsetgo.DecodeReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(3, 1); got != (color.NRGBA{77, 77, 77, 255}) {
		t.Errorf("base pixel = %v", got)
	}
}

func TestResourceOffsetAndCubemapFaceCount(t *testing.T) {
	for _, tc := range []struct {
		minor uint32
		first uint16
		faces int
	}{{3, 0, 7}, {4, 65535, 6}, {5, 0, 6}} {
		data := header(tc.minor, 5, 2, 2, 2, 2)
		le.PutUint32(data[20:], 0x4000)
		le.PutUint16(data[26:], tc.first)
		copy(data[80:], "CRC\x02")
		le.PutUint32(data[84:], 0xdeadbeef)
		data[88] = 0x30
		le.PutUint32(data[92:], 112)
		cfg, err := vtf.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != 2 || cfg.Height != 2 {
			t.Fatalf("config = %+v, %v", cfg, err)
		}
		data = append(data, make([]byte, 16+tc.faces*5)...)
		data[112+tc.faces] = 66
		img, err := vtf.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != (color.NRGBA{66, 66, 66, 255}) {
			t.Errorf("version 7.%d: base pixel = %v", tc.minor, got)
		}
	}
}

func TestInvalidInput(t *testing.T) {
	for name, modify := range map[string]func([]byte){
		"version":                func(d []byte) { d[8] = 7 },
		"header":                 func(d []byte) { d[12] = 64 },
		"resources":              func(d []byte) { d[68] = 255 },
		"missing image resource": func(d []byte) { d[80] = 2 },
		"inline image":           func(d []byte) { d[83] = 2 },
		"offset inside header":   func(d []byte) { d[84] = 1 },
		"offset beyond end":      func(d []byte) { le.PutUint32(d[84:], 0xffffffff) },
		"dimensions":             func(d []byte) { le.PutUint32(d[16:], 0xffffffff) },
		"mip count":              func(d []byte) { d[56] = 255 },
		"frames":                 func(d []byte) { d[24] = 0 },
		"truncated image":        func(d []byte) { d[16] = 2 },
		"unsupported palette":    func(d []byte) { d[52] = 7 },
	} {
		t.Run(name, func(t *testing.T) {
			data := header(5, 0, 1, 1, 1, 1)
			data[80], data[84] = 0x30, 88
			data = append(data, 1, 2, 3, 4)
			modify(data)
			if _, err := (vtf.Decoder{}).Decode(data); err == nil {
				t.Fatal("accepted invalid VTF")
			}
		})
	}
}

func TestZeroDepth2DAndConflictingCubemapVolume(t *testing.T) {
	data := append(header(2, 0, 1, 1, 1, 0), 11, 22, 33, 44)
	le.PutUint16(data[63:], 0)
	img, err := vtf.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.NRGBA{11, 22, 33, 44}) {
		t.Fatalf("got %v", got)
	}

	le.PutUint16(data[63:], 2)
	le.PutUint32(data[20:], 0x4000)
	if _, err := vtf.DecodeConfig(bytes.NewReader(data)); err == nil {
		t.Fatal("accepted volume cubemap")
	}
}

func TestFlaggedDXT1Alpha(t *testing.T) {
	data := header(0, 13, 1, 1, 1, 0)
	le.PutUint32(data[20:], 0x1000)
	data = append(data, 0, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff)
	img, err := vtf.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.NRGBA{}) {
		t.Fatalf("got %v", got)
	}
}

func TestRejectOverlappingImageAndResource(t *testing.T) {
	data := header(5, 0, 2, 2, 1, 2)
	copy(data[80:], "TXT\x00")
	data[84], data[88], data[92] = 108, 0x30, 96
	data = append(data, make([]byte, 16)...)
	if _, err := vtf.Decode(bytes.NewReader(data)); err == nil {
		t.Fatal("image extends into following resource")
	}
}

func TestATIBlockFormats(t *testing.T) {
	// Selector 1 on pixel 1 selects the second endpoint in each channel.
	red := []byte{201, 52, 8, 0, 0, 0, 0, 0}
	green := []byte{19, 174, 8, 0, 0, 0, 0, 0}
	for _, tc := range []struct {
		id            uint32
		name          string
		block         []byte
		first, second color.NRGBA
	}{
		{35, "ATI1N", red, color.NRGBA{201, 201, 201, 255}, color.NRGBA{52, 52, 52, 255}},
		{38, "ATI1N", red, color.NRGBA{201, 201, 201, 255}, color.NRGBA{52, 52, 52, 255}},
		{34, "ATI2N", append(bytes.Clone(red), green...), color.NRGBA{201, 19, 0, 255}, color.NRGBA{52, 174, 0, 255}},
		{37, "ATI2N", append(bytes.Clone(red), green...), color.NRGBA{201, 19, 0, 255}, color.NRGBA{52, 174, 0, 255}},
	} {
		t.Run(fmt.Sprint(tc.id), func(t *testing.T) {
			data := header(5, tc.id, 8, 2, 2, 2)
			data[80], data[88] = 0x30, 0x01
			le.PutUint32(data[84:], 96)
			le.PutUint32(data[92:], uint32(96+3*len(tc.block)))
			cfg, err := vtf.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != 8 || cfg.Height != 2 {
				t.Fatalf("config %v, %v", cfg, err)
			}
			// A 4x1 mip, then two adjacent blocks in the 8x2 base level.
			data = append(data, make([]byte, len(tc.block))...)
			data = append(data, tc.block...)
			data = append(data, tc.block...)
			end := len(data)
			data = append(data, make([]byte, 8)...)
			img, err := picsetgo.DecodeBySignature(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["pixelFormat"] != tc.name || img.At(4, 0) != tc.first || img.At(5, 0) != tc.second || img.At(7, 1) != tc.first {
				t.Fatalf("format %v, pixels %v %v %v", img.Meta["pixelFormat"], img.At(4, 0), img.At(5, 0), img.At(7, 1))
			}
			if _, err := vtf.Decode(bytes.NewBuffer(data[:end-1])); err == nil {
				t.Fatal("accepted truncated base image")
			}
		})
	}
}

func TestATIRejectsConflictingPackedSurface(t *testing.T) {
	// The Alien Swarm enumeration assigns 37 and 38 to BGRA1010102 and R16F.
	for _, tc := range []struct {
		id            uint32
		bytesPerPixel int
	}{{37, 4}, {38, 2}} {
		data := append(header(5, tc.id, 8, 8, 1, 0), make([]byte, 64*tc.bytesPerPixel)...)
		if _, err := (vtf.Decoder{}).Decode(data); err == nil {
			t.Errorf("treated packed format %d as ATI", tc.id)
		}
	}
}
