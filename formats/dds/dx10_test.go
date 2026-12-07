package dds

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func buildDX10DDS(width, height int, format, alphaMode uint32, blocks []byte) []byte {
	data := buildAlphaDDS("DX10", width, height, make([]byte, 20))
	binary.LittleEndian.PutUint32(data[128:], format)
	binary.LittleEndian.PutUint32(data[132:], 3)
	binary.LittleEndian.PutUint32(data[140:], 1)
	binary.LittleEndian.PutUint32(data[144:], alphaMode)
	return append(data, blocks...)
}

func TestDX10BCFormatsPixelsAndMetadata(t *testing.T) {
	for _, tc := range []struct {
		format      uint32
		compression string
		sRGB        bool
		block       []byte
		want        [4]color.NRGBA
	}{
		{71, "DXT1", false, buildDXT1Block(0xf800, 0x001f, [16]uint8{0, 1, 2, 3}), [4]color.NRGBA{{255, 0, 0, 255}, {0, 0, 255, 255}, {170, 0, 85, 255}, {85, 0, 170, 255}}},
		{72, "DXT1", true, buildDXT1Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3}), [4]color.NRGBA{{0, 0, 255, 255}, {255, 0, 0, 255}, {127, 0, 127, 255}, {}}},
		{74, "DXT3", false, buildDXT3Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3}, [16]uint8{0, 5, 10, 15}), [4]color.NRGBA{{0, 0, 255, 0}, {255, 0, 0, 85}, {85, 0, 170, 170}, {170, 0, 85, 255}}},
		{75, "DXT3", true, buildDXT3Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3}, [16]uint8{0, 5, 10, 15}), [4]color.NRGBA{{0, 0, 255, 0}, {255, 0, 0, 85}, {85, 0, 170, 170}, {170, 0, 85, 255}}},
		{77, "DXT5", false, buildDXT5Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3}, 200, 10, [16]uint8{0, 1, 2, 7}), [4]color.NRGBA{{0, 0, 255, 200}, {255, 0, 0, 10}, {85, 0, 170, 172}, {170, 0, 85, 37}}},
		{78, "DXT5", true, buildDXT5Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3}, 10, 200, [16]uint8{0, 2, 6, 7}), [4]color.NRGBA{{0, 0, 255, 10}, {255, 0, 0, 48}, {85, 0, 170, 0}, {170, 0, 85, 255}}},
	} {
		t.Run(fmt.Sprint(tc.format), func(t *testing.T) {
			data := buildDX10DDS(4, 1, tc.format, 1, tc.block)
			original := bytes.Clone(data)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 4, 1) || img.Format != "dds" {
				t.Fatalf("image=%+v", img)
			}
			for key, want := range map[string]any{"header": "DX10", "compression": tc.compression, "dxgiFormat": tc.format, "resourceDimension": uint32(3), "arraySize": uint32(1), "miscFlag": uint32(0), "miscFlags2": uint32(1), "alphaMode": uint32(1), "sRGB": tc.sRGB, "mipmapCount": uint32(1)} {
				if got := img.Meta[key]; got != want {
					t.Fatalf("meta[%s]=%v (%T), want %v (%T)", key, got, got, want, want)
				}
			}
			if len(img.Warnings) != 0 {
				t.Fatalf("warnings=%v", img.Warnings)
			}
			encoded, err := picsetgo.EncodePNG(img)
			if err != nil {
				t.Fatal(err)
			}
			pngImg, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for x, want := range tc.want {
				for _, gotImg := range []image.Image{img, pngImg} {
					if got := color.NRGBAModel.Convert(gotImg.At(x, 0)); got != want {
						t.Fatalf("pixel %d=%v, want %v", x, got, want)
					}
				}
			}
			cfg, err := DecodeConfig(bytes.NewReader(data[:148]))
			if err != nil || cfg.Width != 4 || cfg.Height != 1 || cfg.ColorModel != color.NRGBAModel {
				t.Fatalf("config=%v error=%v", cfg, err)
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode changed input")
			}
		})
	}
}

func TestDX10AlphaModes(t *testing.T) {
	block := buildDXT5Block(0x4104, 0, [16]uint8{0, 0, 0, 0}, 128, 0, [16]uint8{0, 1, 7, 6})
	for _, tc := range []struct {
		mode uint32
		want [4]color.NRGBA
	}{
		{0, [4]color.NRGBA{{65, 32, 32, 128}, {65, 32, 32, 0}, {65, 32, 32, 18}, {65, 32, 32, 36}}},
		{1, [4]color.NRGBA{{65, 32, 32, 128}, {65, 32, 32, 0}, {65, 32, 32, 18}, {65, 32, 32, 36}}},
		{2, [4]color.NRGBA{{129, 63, 63, 128}, {}, {255, 255, 255, 18}, {255, 226, 226, 36}}},
		{3, [4]color.NRGBA{{65, 32, 32, 255}, {65, 32, 32, 255}, {65, 32, 32, 255}, {65, 32, 32, 255}}},
	} {
		t.Run(fmt.Sprint(tc.mode), func(t *testing.T) {
			img, err := (Decoder{}).Decode(buildDX10DDS(4, 1, 77, tc.mode, block))
			if err != nil {
				t.Fatal(err)
			}
			for x, want := range tc.want {
				if got := color.NRGBAModel.Convert(img.At(x, 0)); got != want {
					t.Fatalf("pixel %d=%v, want %v", x, got, want)
				}
			}
		})
	}
	// Opaque BC1 keeps the fourth color opaque black rather than transparent.
	img, err := (Decoder{}).Decode(buildDX10DDS(1, 1, 71, 3, buildDXT1Block(0, 0xffff, [16]uint8{3})))
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{A: 255}) {
		t.Fatalf("opaque BC1=%v", got)
	}
}

func TestDX10RejectsUnsupportedAndInvalidHeaders(t *testing.T) {
	for _, tc := range []struct {
		name    string
		offset  int
		value   uint32
		message string
	}{
		{"unknown format", 128, 0, "DXGI"}, {"typeless RGBA8", 128, 27, "DXGI"},
		{"typeless BC1", 128, 70, "DXGI"}, {"typeless BC2", 128, 73, "DXGI"}, {"typeless BC3", 128, 76, "DXGI"}, {"typeless BC7", 128, 97, "DXGI"},
		{"1D", 132, 2, "dimension"}, {"3D", 132, 4, "dimension"}, {"unknown dimension", 132, 0, "dimension"},
		{"cube", 136, 4, "cube"}, {"unknown misc flag", 136, 1, "misc"},
		{"empty array", 140, 0, "array"}, {"array", 140, 2, "array"}, {"huge array", 140, 0xffffffff, "array"},
		{"custom alpha", 144, 4, "alpha"}, {"invalid alpha", 144, 7, "alpha"}, {"reserved alpha flags", 144, 8, "alpha"},
		{"legacy cube", 112, 0x200, "cube"}, {"legacy cube face", 112, 0x400, "cube"}, {"legacy volume", 112, 0x200000, "volume"},
		{"legacy depth", 24, 2, "depth"}, {"legacy depth flag", 8, 0x800000, "depth"},
		{"bad DDS header", 4, 123, "header"}, {"bad pixel header", 76, 31, "size"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := buildDX10DDS(4, 4, 77, 1, make([]byte, 16))
			binary.LittleEndian.PutUint32(data[tc.offset:], tc.value)
			img, err := (Decoder{}).Decode(data)
			if img != nil || err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.message)) {
				t.Fatalf("image=%v error=%v, want %s", img, err, tc.message)
			}
			if _, err := DecodeConfig(bytes.NewReader(data)); err == nil || !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.message)) {
				t.Fatalf("config error=%v, want %s", err, tc.message)
			}
		})
	}
}

func TestDX10TruncationAndClippedBlocks(t *testing.T) {
	// Four BC3 blocks; the bottom/right three blocks are clipped to 5x5.
	var blocks []byte
	for _, c := range []uint16{0xf800, 0x07e0, 0x001f, 0xffff} {
		blocks = append(blocks, buildDXT5Block(c, 0, [16]uint8{}, 128, 0, [16]uint8{})...)
	}
	data := buildDX10DDS(5, 5, 77, 1, blocks)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	palette := [4]color.NRGBA{{255, 0, 0, 128}, {0, 255, 0, 128}, {0, 0, 255, 128}, {255, 255, 255, 128}}
	for y := 0; y < 5; y++ {
		for x := 0; x < 5; x++ {
			if got := color.NRGBAModel.Convert(img.At(x, y)); got != palette[(y/4)*2+x/4] {
				t.Fatalf("pixel(%d,%d)=%v", x, y, got)
			}
		}
	}
	for end := 128; end < len(data); end++ {
		if img, err := (Decoder{}).Decode(data[:end]); err == nil || img != nil || !strings.Contains(err.Error(), "truncated") {
			t.Fatalf("prefix %d: image=%v error=%v", end, img, err)
		}
		_, err := DecodeConfig(bytes.NewReader(data[:end]))
		if (end < 148) != (err != nil) {
			t.Fatalf("prefix %d: config error=%v", end, err)
		}
	}
	// Config must leave pixel bytes unread even when more input is available.
	r := bytes.NewReader(data)
	if _, err := DecodeConfig(r); err != nil {
		t.Fatal(err)
	}
	if r.Len() != len(blocks) {
		t.Fatalf("config consumed raster bytes: remaining=%d", r.Len())
	}
}

func TestDX10BaseMipmapWarning(t *testing.T) {
	data := buildDX10DDS(1, 1, 71, 0, buildDXT1Block(0xf800, 0, [16]uint8{}))
	binary.LittleEndian.PutUint32(data[28:], 2)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["mipmapCount"] != uint32(2) || len(img.Frames) != 0 || len(img.Warnings) != 1 || !strings.Contains(img.Warnings[0], "mipmap") {
		t.Fatalf("image=%+v", img)
	}
	if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: 255}) {
		t.Fatalf("base pixel=%v", got)
	}
}

func TestDX10RejectsInvalidDimensions(t *testing.T) {
	for _, dims := range [][2]uint32{{0, 4}, {4, 0}, {100001, 1001}, {0xffffffff, 4}} {
		data := buildDX10DDS(4, 4, 71, 0, nil)
		binary.LittleEndian.PutUint32(data[16:], dims[0])
		binary.LittleEndian.PutUint32(data[12:], dims[1])
		if img, err := (Decoder{}).Decode(data); img != nil || err == nil {
			t.Fatalf("dimensions=%v image=%v error=%v", dims, img, err)
		}
		if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Fatalf("config accepted %v", dims)
		}
	}
}
