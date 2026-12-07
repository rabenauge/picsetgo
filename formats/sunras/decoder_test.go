package sunras

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"os"
	"testing"
)

func TestExternalRGBAndPalette(t *testing.T) {
	for _, name := range []string{"imagemagick.ras", "netpbm-rle.ras"} {
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		reader := bytes.NewReader(data)
		cfg, err := DecodeConfig(reader)
		if err != nil || cfg.Width != 3 || cfg.Height != 2 {
			t.Fatalf("%s config %v %v", name, cfg, err)
		}
		if reader.Len() != len(data)-32-int(binary.BigEndian.Uint32(data[28:])) {
			t.Fatal("DecodeConfig read raster bytes")
		}
		img, err := Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range []color.RGBA{{1, 2, 3, 255}, {12, 17, 29, 255}, {240, 230, 220, 255}, {200, 30, 10, 255}, {0, 128, 255, 255}, {3, 7, 9, 255}} {
			if got := color.RGBAModel.Convert(img.At(i%3, i/3)); got != c {
				t.Errorf("%s pixel %d=%v want %v", name, i, got, c)
			}
		}
	}
}

func raster(w, h, depth, kind int, m, pixels []byte) []byte {
	var b []byte
	var mapType uint32
	if len(m) > 0 {
		mapType = 1
	}
	for _, v := range []uint32{0x59a66a95, uint32(w), uint32(h), uint32(depth), uint32(len(pixels)), uint32(kind), mapType, uint32(len(m))} {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	b = append(b, m...)
	return append(b, pixels...)
}

func TestRasterModes(t *testing.T) {
	old := raster(1, 1, 24, 0, nil, []byte{33, 22, 11, 0})
	clear(old[16:20])
	for _, tc := range []struct {
		name string
		data []byte
		want []color.RGBA
	}{
		{"old", old, []color.RGBA{{11, 22, 33, 255}}},
		{"standard-xbgr", raster(1, 1, 32, 1, nil, []byte{99, 33, 22, 11}), []color.RGBA{{11, 22, 33, 255}}},
		{"rgb-xrgb", raster(1, 1, 32, 3, nil, []byte{99, 11, 22, 33}), []color.RGBA{{11, 22, 33, 255}}},
		{"gray4", raster(3, 1, 4, 1, nil, []byte{0xaf, 0x20}), []color.RGBA{{170, 170, 170, 255}, {255, 255, 255, 255}, {34, 34, 34, 255}}},
		{"mono", raster(2, 1, 1, 1, nil, []byte{0x80, 0xff}), []color.RGBA{{0, 0, 0, 255}, {255, 255, 255, 255}}},
		{"mono-map", raster(2, 1, 1, 1, []byte{10, 11, 20, 21, 30, 31}, []byte{0x80, 0}), []color.RGBA{{11, 21, 31, 255}, {10, 20, 30, 255}}},
		{"rle across padded rows", raster(1, 3, 8, 2, nil, []byte{0x80, 2, 42, 0, 0x80, 0, 0}), []color.RGBA{{42, 42, 42, 255}, {42, 42, 42, 255}, {128, 128, 128, 255}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			w := img.Bounds().Dx()
			for i, c := range tc.want {
				if got := color.RGBAModel.Convert(img.At(i%w, i/w)); got != c {
					t.Errorf("pixel %d=%v want %v", i, got, c)
				}
			}
		})
	}
}

func TestMalformed(t *testing.T) {
	for _, b := range [][]byte{
		raster(0, 1, 8, 1, nil, nil), raster(100000, 100000, 8, 1, nil, nil), raster(1, 1, 16, 1, nil, []byte{0, 0}),
		raster(1, 1, 8, 2, nil, []byte{0x80}), raster(1, 1, 8, 2, nil, []byte{0x80, 1}), raster(1, 1, 8, 2, nil, []byte{0x80, 2, 9}),
		raster(1, 1, 8, 1, nil, []byte{7}), raster(1, 1, 8, 1, []byte{1, 2, 3}, []byte{1, 0}), raster(1, 1, 8, 1, []byte{1, 2}, []byte{0, 0}),
	} {
		if img, err := (Decoder{}).Decode(b); err == nil || img != nil {
			t.Errorf("accepted malformed %x", b)
		}
	}
}
