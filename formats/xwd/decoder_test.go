package xwd_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo/formats/xwd"
)

func TestDecodeRGB565WithPaddedRows(t *testing.T) {
	data := dump(binary.BigEndian, [25]uint32{
		2: 2, 3: 16, 4: 2, 5: 2, 7: 1, 8: 16, 10: 16,
		11: 16, 12: 6, 13: 4, 14: 0xf800, 15: 0x07e0, 16: 0x001f,
	}, nil, []byte{0xf8, 0, 0x01, 0x60, 0xff, 0xff, 0, 0x1f, 0xff, 0xff, 0xff, 0xff})

	checkPixels(t, data, 2, 2, []color.RGBA64{
		{R: 65535, A: 65535}, {G: 0x2d2d, A: 65535},
		{B: 65535, A: 65535}, {R: 65535, G: 65535, B: 65535, A: 65535},
	})
}

func TestDecodePackedIndicesUseColorTablePixelValues(t *testing.T) {
	// A little-endian file header and colormap are independent of the
	// big-endian (high nibble first) ZPixmap raster.
	data := dump(binary.LittleEndian, [25]uint32{
		2: 2, 3: 4, 4: 3, 5: 1, 7: 1, 8: 8, 10: 8, 11: 4, 12: 2, 13: 3,
	}, [][4]uint32{{9, 0x3456, 0, 0}, {2, 0, 0x789a, 0}}, []byte{0x29, 0x2f})

	green := color.RGBA64{G: 0x789a, A: 65535}
	checkPixels(t, data, 3, 1, []color.RGBA64{green, {R: 0x3456, A: 65535}, green})
}

func TestByteAlignedTrueColor(t *testing.T) {
	want := []color.RGBA64{
		{R: 0x1212, G: 0x3434, B: 0x5656, A: 65535},
		{R: 0x9a9a, G: 0xbcbc, B: 0xdede, A: 65535},
	}
	for _, tc := range []struct {
		bpp, msb, red, green, blue uint32
		raster                     []byte
	}{
		// 24-bit rows have one byte of padding.
		{24, 0, 0xff0000, 0xff00, 0xff, []byte{0x56, 0x34, 0x12, 0xff, 0xde, 0xbc, 0x9a, 0xff}},
		{24, 1, 0xff0000, 0xff00, 0xff, []byte{0x12, 0x34, 0x56, 0xff, 0x9a, 0xbc, 0xde, 0xff}},
		// The unused byte in a 32-bit pixel may sit between color channels.
		{32, 0, 0xff, 0xff0000, 0xff000000, []byte{0x12, 0xaa, 0x34, 0x56, 0x9a, 0xbb, 0xbc, 0xde}},
		{32, 1, 0xff, 0xff0000, 0xff000000, []byte{0x56, 0x34, 0xaa, 0x12, 0xde, 0xbc, 0xbb, 0x9a}},
	} {
		h := [25]uint32{2: 2, 3: tc.bpp, 4: 1, 5: 2, 7: tc.msb, 8: 32, 10: 32,
			11: tc.bpp, 12: 4, 13: 4, 14: tc.red, 15: tc.green, 16: tc.blue}
		t.Run(fmt.Sprintf("%d-msb%d", tc.bpp, tc.msb), func(t *testing.T) {
			checkPixels(t, dump(binary.BigEndian, h, nil, tc.raster), 1, 2, want)
		})
	}
}

func TestDecodeXYPlanesWithMixedByteAndBitOrder(t *testing.T) {
	data := dump(binary.BigEndian, [25]uint32{
		2: 1, 3: 2, 4: 3, 5: 2, 6: 7, 8: 16, 9: 1, 10: 16, 11: 1, 12: 2, 13: 3,
	}, [][4]uint32{{0, 0, 0, 0}, {1, 65535, 0, 0}, {2, 0, 65535, 0}, {3, 0, 0, 65535}},
		[]byte{0x40, 0x01, 0x80, 0x00, 0xc0, 0x00, 0x80, 0x01})

	red, green, blue := color.RGBA64{R: 65535, A: 65535}, color.RGBA64{G: 65535, A: 65535}, color.RGBA64{B: 65535, A: 65535}
	checkPixels(t, data, 3, 2, []color.RGBA64{green, red, blue, red, blue, {A: 65535}})
}

func TestDecodeDirectColorUsesIndependentRamps(t *testing.T) {
	data := dump(binary.BigEndian, [25]uint32{
		2: 2, 3: 6, 4: 1, 5: 1, 8: 8, 10: 8, 11: 8, 12: 1, 13: 5,
		14: 0x30, 15: 0x0c, 16: 0x03,
	}, [][4]uint32{{0x3f, 0x0102, 0x0304, 0x0506}, {0x15, 0x4567, 0x2345, 0x1234}},
		[]byte{0x37})

	checkPixels(t, data, 1, 1, []color.RGBA64{{R: 0x0102, G: 0x2345, B: 0x0506, A: 65535}})
}

func TestDecodeMonochromeWithoutColorTable(t *testing.T) {
	data := dump(binary.BigEndian, [25]uint32{
		2: 2, 3: 1, 4: 4, 5: 1, 7: 1, 8: 32, 9: 1, 10: 8, 11: 1, 12: 1,
	}, nil, []byte{0x60})

	white := color.RGBA64{R: 65535, G: 65535, B: 65535, A: 65535}
	checkPixels(t, data, 4, 1, []color.RGBA64{white, {A: 65535}, {A: 65535}, white})
}

func TestDecodeConfigStopsAfterFixedHeader(t *testing.T) {
	data := dump(binary.BigEndian, [25]uint32{
		2: 2, 3: 8, 4: 3, 5: 2, 8: 8, 10: 8, 11: 8, 12: 3, 13: 3,
	}, [][4]uint32{{0, 0, 0, 0}}, nil)
	r := bytes.NewReader(data)
	cfg, err := xwd.DecodeConfig(iotest.OneByteReader(r))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 3 || cfg.Height != 2 || cfg.ColorModel != color.RGBA64Model || r.Len() != len(data)-100 {
		t.Fatalf("config = %+v, unread bytes = %d", cfg, r.Len())
	}
}

func TestDecodeRejectsInvalidLayout(t *testing.T) {
	valid := dump(binary.BigEndian, [25]uint32{
		2: 2, 3: 24, 4: 2, 5: 1, 8: 32, 10: 32, 11: 32, 12: 8, 13: 4,
		14: 0xff0000, 15: 0xff00, 16: 0xff,
	}, nil, make([]byte, 8))
	decoder := xwd.Decoder{}
	for _, tc := range []struct {
		name  string
		field int
		value uint32
	}{
		{"old version", 1, 6},
		{"undersized header", 0, 99},
		{"oversized dimensions", 4, 0xffffffff},
		{"short row", 12, 7},
		{"oversized stride", 12, 0xffffffff},
		{"overlapping masks", 14, 0xff00},
		{"oversized color table", 19, 0xffffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Clone(valid)
			binary.BigEndian.PutUint32(data[tc.field*4:], tc.value)
			if decoder.Match(data) {
				t.Fatal("invalid layout matched")
			}
			if _, err := xwd.DecodeConfig(bytes.NewReader(data)); err == nil {
				t.Fatal("DecodeConfig accepted invalid layout")
			}
		})
	}
	for _, size := range []int{99, 101, len(valid) - 1} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			data := valid[:size]
			if decoder.Match(data) {
				t.Fatal("truncated file matched")
			}
			if img, err := decoder.Decode(data); img != nil || err == nil {
				t.Fatalf("Decode returned %v, %v", img, err)
			}
		})
	}
}

func dump(order binary.ByteOrder, header [25]uint32, colors [][4]uint32, raster []byte) []byte {
	data := make([]byte, 104)
	header[0], header[1], header[19] = 104, 7, uint32(len(colors))
	for i, field := range header {
		order.PutUint32(data[i*4:], field)
	}
	copy(data[100:], "win\x00")
	for _, entry := range colors {
		var record [12]byte
		order.PutUint32(record[:], entry[0])
		for i, sample := range entry[1:] {
			order.PutUint16(record[4+i*2:], uint16(sample))
		}
		record[10] = 7
		data = append(data, record[:]...)
	}
	return append(data, raster...)
}

func checkPixels(t *testing.T, data []byte, width, height int, want []color.RGBA64) {
	t.Helper()
	img, err := xwd.Decode(iotest.OneByteReader(bytes.NewReader(data)))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, width, height) {
		t.Fatalf("bounds = %v", img.Bounds())
	}
	for i, expected := range want {
		x, y := i%width, i/width
		if got := color.RGBA64Model.Convert(img.At(x, y)); got != expected {
			t.Errorf("pixel (%d, %d) = %v, want %v", x, y, got, expected)
		}
	}
}
