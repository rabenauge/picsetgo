package dds

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/color"
	"io"
	"testing"
)

func TestDXGIIntegerPixels(t *testing.T) {
	words := func(v ...uint16) (p []byte) {
		for _, x := range v {
			p = binary.LittleEndian.AppendUint16(p, x)
		}
		return p
	}
	dwords := func(v ...uint32) (p []byte) {
		for _, x := range v {
			p = binary.LittleEndian.AppendUint32(p, x)
		}
		return p
	}
	for _, tc := range []struct {
		ids  []uint32
		data []byte
		want color.Color
	}{
		{[]uint32{3}, dwords(0, 0xffffffff, 0x12341234, 0x22222222), color.NRGBA64{0, 65535, 0x1234, 0x2222}},
		{[]uint32{4}, dwords(0x80000000, 0x7fffffff, 0, 0xffffffff), color.NRGBA64{0, 65535, 32768, 32767}},
		{[]uint32{7}, dwords(0, 0xffffffff, 0x12341234), color.NRGBA64{0, 65535, 0x1234, 65535}},
		{[]uint32{8}, dwords(0x80000000, 0x7fffffff, 0), color.NRGBA64{0, 65535, 32768, 65535}},
		{[]uint32{11, 12}, words(0x1234, 0xabcd, 0, 0xfedc), color.NRGBA64{0x1234, 0xabcd, 0, 0xfedc}},
		{[]uint32{13}, words(0x8000, 0x8001, 0, 0x7fff), color.NRGBA64{0, 0, 32768, 65535}},
		{[]uint32{14}, words(0x8000, 0x8001, 0, 0x7fff), color.NRGBA64{0, 1, 32768, 65535}},
		{[]uint32{17}, dwords(0x12341234, 0xffffffff), color.NRGBA64{0x1234, 65535, 0, 65535}},
		{[]uint32{18}, dwords(0, 0x80000000), color.NRGBA64{32768, 0, 0, 65535}},
		{[]uint32{24, 25}, dwords(1 | 512<<10 | 1023<<20 | 2<<30), color.NRGBA64{64, 32800, 65535, 43690}},
		{[]uint32{28, 29, 30}, []byte{32, 128, 255, 1}, color.NRGBA{32, 128, 255, 1}},
		{[]uint32{31}, []byte{0x80, 0x81, 0, 0x7f}, color.NRGBA{0, 0, 128, 255}},
		{[]uint32{32}, []byte{0x80, 0x81, 0, 0x7f}, color.NRGBA{0, 1, 128, 255}},
		{[]uint32{35, 36}, words(0xff00, 0x1111), color.NRGBA64{0xff00, 0x1111, 0, 65535}},
		{[]uint32{37}, words(0x8001, 0x7fff), color.NRGBA64{0, 65535, 0, 65535}},
		{[]uint32{38}, words(0x8001, 0x7fff), color.NRGBA64{1, 65535, 0, 65535}},
		{[]uint32{42}, dwords(0x12341234), color.NRGBA64{0x1234, 0, 0, 65535}},
		{[]uint32{43}, dwords(0x7fffffff), color.NRGBA64{65535, 0, 0, 65535}},
		{[]uint32{49, 50}, []byte{0xff, 0x22}, color.NRGBA{255, 0x22, 0, 255}},
		{[]uint32{51}, []byte{0x81, 0}, color.NRGBA{0, 128, 0, 255}},
		{[]uint32{52}, []byte{0x81, 0}, color.NRGBA{1, 128, 0, 255}},
		{[]uint32{56, 57}, words(0x1234), color.NRGBA64{0x1234, 0, 0, 65535}},
		{[]uint32{58}, words(0x8001), color.NRGBA64{0, 0, 0, 65535}},
		{[]uint32{59}, words(0x8001), color.NRGBA64{1, 0, 0, 65535}},
		{[]uint32{61, 62}, []byte{0x3f}, color.NRGBA{0x3f, 0, 0, 255}},
		{[]uint32{63}, []byte{0x81}, color.NRGBA{0, 0, 0, 255}},
		{[]uint32{64}, []byte{0x81}, color.NRGBA{1, 0, 0, 255}},
		{[]uint32{65}, []byte{0x3f}, color.NRGBA{0, 0, 0, 0x3f}},
		{[]uint32{85}, words(0xf820), color.NRGBA{255, 4, 0, 255}},
		{[]uint32{86}, words(0x801f), color.NRGBA{0, 0, 255, 255}},
		{[]uint32{87, 91}, []byte{0x12, 0x34, 0x56, 0x78}, color.NRGBA{0x56, 0x34, 0x12, 0x78}},
		{[]uint32{88, 93}, []byte{0x12, 0x34, 0x56, 0x78}, color.NRGBA{0x56, 0x34, 0x12, 255}},
		{[]uint32{115}, words(0x1234), color.NRGBA{0x22, 0x33, 0x44, 0x11}},
	} {
		for _, id := range tc.ids {
			t.Run(fmt.Sprint(id), func(t *testing.T) {
				data := buildDX10DDS(1, 1, id, 1, tc.data)
				reader := bytes.NewReader(data)
				cfg, err := DecodeConfig(reader)
				if err != nil {
					t.Fatal(err)
				}
				model := color.NRGBAModel
				if _, wide := tc.want.(color.NRGBA64); wide {
					model = color.NRGBA64Model
				}
				if cfg.ColorModel != model || cfg.Width != 1 || cfg.Height != 1 || reader.Len() != len(tc.data) {
					t.Fatalf("config %v, remaining bytes %d", cfg, reader.Len())
				}
				img, err := (Decoder{}).Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				if got := img.At(0, 0); got != tc.want {
					t.Fatalf("pixel=%v, want %v", got, tc.want)
				}
				if want := id == 29 || id == 91 || id == 93; img.Meta["sRGB"] != want {
					t.Errorf("sRGB=%v, want %t", img.Meta["sRGB"], want)
				}
				stream, err := DecodeMipLevel(boundedRequestReader{bytes.NewReader(data)}, 0)
				if err != nil || stream.At(0, 0) != tc.want {
					t.Fatalf("streamed image=%v, err=%v", stream, err)
				}
			})
		}
	}
}

func TestDXGIIntegerAlphaModes(t *testing.T) {
	for _, tc := range []struct {
		id, mode uint32
		p        []byte
		want     color.Color
	}{
		// sRGB 137 decodes to 0.25016 linear. Dividing by 128/255 yields sRGB 187.
		{29, 2, []byte{137, 0, 0, 128}, color.NRGBA{187, 0, 0, 128}},
		{91, 2, []byte{0, 0, 137, 128}, color.NRGBA{187, 0, 0, 128}},
		{28, 2, []byte{32, 100, 64, 64}, color.NRGBA{127, 255, 255, 64}},
		{28, 2, []byte{32, 100, 64, 0}, color.NRGBA{}},
		{28, 3, []byte{32, 100, 64, 0}, color.NRGBA{32, 100, 64, 255}},
		{11, 2, []byte{0, 0x40, 0xff, 0xff, 0, 0, 0, 0x80}, color.NRGBA64{32767, 65535, 0, 32768}},
		{11, 2, []byte{0, 0x40, 0xff, 0xff, 0, 0, 0, 0}, color.NRGBA64{}},
		{11, 3, []byte{0x34, 0x12, 0xcd, 0xab, 0, 0, 0, 0}, color.NRGBA64{0x1234, 0xabcd, 0, 65535}},
	} {
		img, err := (Decoder{}).Decode(buildDX10DDS(1, 1, tc.id, tc.mode, tc.p))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != tc.want {
			t.Errorf("format %d alpha mode %d=%v, want %v", tc.id, tc.mode, got, tc.want)
		}
	}
}

func TestDXGIIntegerPaddedChunkedRows(t *testing.T) {
	const width = 3000 // 12-byte RGB pixels do not divide the 32 KiB read buffer.
	const pitch = width*12 + 16
	p := make([]byte, pitch*2)
	for y := range 2 {
		for x := range width {
			binary.LittleEndian.PutUint32(p[y*pitch+x*12:], uint32(x+y*width)*0x10001)
		}
	}
	data := buildDX10DDS(width, 2, 7, 0, p)
	binary.LittleEndian.PutUint32(data[8:], ddsdPitch)
	binary.LittleEndian.PutUint32(data[20:], pitch)
	img, err := DecodeMipLevel(boundedRequestReader{bytes.NewReader(data)}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for y := range 2 {
		for x := range width {
			if got := img.At(x, y); got != (color.NRGBA64{R: uint16(x + y*width), A: 65535}) {
				t.Fatalf("pixel %d,%d = %v", x, y, got)
			}
		}
	}
}

func TestDXGIIntegerOutputLimit(t *testing.T) {
	// R16 fits the source limit, while its 16-bit RGBA image would need 600 MB.
	data := buildDX10DDS(10000, 7500, 56, 0, nil)
	if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
		t.Fatal("accepted oversized 16-bit output")
	}
}

func TestDXGIMipsUsePackedRowsBelowBase(t *testing.T) {
	// R8 has an explicit, 4-byte-aligned base pitch. Extra bytes at EOF
	// can make this look like a DWORD-aligned legacy chain.
	data := buildDX10DDS(3, 4, 61, 0, append(make([]byte, 16), 10, 20, 30, 0, 90, 0, 0, 0, 0, 0, 0, 0))
	binary.LittleEndian.PutUint32(data[8:], ddsdPitch)
	binary.LittleEndian.PutUint32(data[20:], 4)
	binary.LittleEndian.PutUint32(data[28:], 3)
	for level, want := range map[int]byte{1: 20, 2: 30} {
		for _, r := range []io.Reader{bytes.NewReader(data), bytes.NewBuffer(data)} {
			img, err := DecodeMipLevel(r, level)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, img.Bounds().Max.Y-1); got != (color.NRGBA{R: want, A: 255}) {
				t.Errorf("level %d, last pixel %v", level, got)
			}
		}
	}
}
