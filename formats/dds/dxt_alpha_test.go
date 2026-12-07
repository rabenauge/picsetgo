package dds

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func buildAlphaDDS(fourCC string, width, height int, blocks []byte) []byte {
	data := buildDXT1DDS(width, height, blocks)
	copy(data[84:88], fourCC)
	return data
}

func buildDXT3Block(color0, color1 uint16, colors [16]uint8, alpha [16]uint8) []byte {
	block := make([]byte, 8, 16)
	for i, a := range alpha {
		block[i/2] |= (a & 15) << uint((i%2)*4)
	}
	return append(block, buildDXT1Block(color0, color1, colors)...)
}

func buildDXT5Block(color0, color1 uint16, colors [16]uint8, a0, a1 byte, indices [16]uint8) []byte {
	var packed uint64
	for i, index := range indices {
		packed |= uint64(index&7) << uint(3*i)
	}
	block := make([]byte, 8, 16)
	binary.LittleEndian.PutUint64(block, packed<<16|uint64(a1)<<8|uint64(a0))
	return append(block, buildDXT1Block(color0, color1, colors)...)
}

func TestDecodePremultipliedDXTMipmap(t *testing.T) {
	// The first three texels have the same encoded RGB (65, 64, 123)
	// with partial, zero and full opacity, respectively.
	const rgb565 = 0x420f
	for _, tc := range []struct {
		fourCC string
		block  []byte
	}{
		{"DXT2", buildDXT3Block(rgb565, 0, [16]uint8{}, [16]uint8{5, 0, 15})},
		{"DXT4", buildDXT5Block(rgb565, 0, [16]uint8{}, 85, 255, [16]uint8{0, 6, 7})},
	} {
		t.Run(tc.fourCC, func(t *testing.T) {
			// Skip a two-block base mipmap. The 3x1 mip clips the last
			// column and three rows of its only block.
			data := buildAlphaDDS(tc.fourCC, 7, 3, append(make([]byte, 32), tc.block...))
			binary.LittleEndian.PutUint32(data[28:32], 2)
			for _, decode := range []func() (*picsetgo.Image, error){
				func() (*picsetgo.Image, error) { return (Decoder{}).DecodeMipLevel(data, 1) },
				func() (*picsetgo.Image, error) { return DecodeMipLevel(bytes.NewBuffer(data), 1) },
			} {
				img, err := decode()
				if err != nil {
					t.Fatal(err)
				}
				if img.Bounds() != image.Rect(0, 0, 3, 1) {
					t.Fatalf("mip bounds = %v", img.Bounds())
				}
				for x, want := range []color.NRGBA{{195, 192, 255, 85}, {}, {65, 64, 123, 255}} {
					if got := img.At(x, 0); got != want {
						t.Errorf("pixel %d = %v, want %v", x, got, want)
					}
				}
				hw := img.Hardware.(DDSMetadata)
				if img.Meta["compression"] != tc.fourCC || img.Meta["alphaMode"] != uint32(2) ||
					hw.Compression != tc.fourCC || hw.AlphaMode != "Premultiplied" {
					t.Errorf("source metadata = %v, hardware = %+v", img.Meta, hw)
				}
			}
		})
	}
}

func TestDecodeDXT3ExplicitAlphaAndFourColors(t *testing.T) {
	// Every alpha nibble is used once. In particular, endpoint order must not
	// select DXT1's three-color/transparent mode for DXT3.
	for _, tc := range []struct {
		name   string
		c0, c1 uint16
		colors [4]color.NRGBA
	}{
		{"descending", 0xf800, 0x001f, [4]color.NRGBA{{255, 0, 0, 255}, {0, 0, 255, 255}, {170, 0, 85, 255}, {85, 0, 170, 255}}},
		{"ascending", 0x001f, 0xf800, [4]color.NRGBA{{0, 0, 255, 255}, {255, 0, 0, 255}, {85, 0, 170, 255}, {170, 0, 85, 255}}},
		{"equal", 0x07e0, 0x07e0, [4]color.NRGBA{{0, 255, 0, 255}, {0, 255, 0, 255}, {0, 255, 0, 255}, {0, 255, 0, 255}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			indices := [16]uint8{0, 1, 2, 3, 3, 2, 1, 0, 1, 0, 3, 2, 2, 3, 0, 1}
			alpha := [16]uint8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
			data := buildAlphaDDS("DXT3", 4, 4, buildDXT3Block(tc.c0, tc.c1, indices, alpha))
			original := bytes.Clone(data)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != "dds" || img.Meta["compression"] != "DXT3" {
				t.Fatalf("metadata=%+v", img)
			}
			wantAlpha := [16]uint8{0, 17, 34, 51, 68, 85, 102, 119, 136, 153, 170, 187, 204, 221, 238, 255}
			for i, index := range indices {
				want := tc.colors[index]
				want.A = wantAlpha[i]
				if got := color.NRGBAModel.Convert(img.At(i%4, i/4)); got != want {
					t.Fatalf("pixel %d=%v, want %v", i, got, want)
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode changed input")
			}
		})
	}
}

func TestDecodeDXT5AlphaInterpolationModes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		a0, a1 byte
		alpha  [8]uint8
	}{
		{"six interpolated", 200, 10, [8]uint8{200, 10, 172, 145, 118, 91, 64, 37}},
		{"four interpolated", 10, 200, [8]uint8{10, 200, 48, 86, 124, 162, 0, 255}},
		{"equal endpoints", 77, 77, [8]uint8{77, 77, 77, 77, 77, 77, 0, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			colors := [16]uint8{0, 1, 2, 3, 0, 1, 2, 3, 3, 2, 1, 0, 3, 2, 1, 0}
			indices := [16]uint8{0, 1, 2, 3, 4, 5, 6, 7, 7, 6, 5, 4, 3, 2, 1, 0}
			data := buildAlphaDDS("DXT5", 4, 4, buildDXT5Block(0x001f, 0xf800, colors, tc.a0, tc.a1, indices))
			original := bytes.Clone(data)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["compression"] != "DXT5" {
				t.Fatalf("metadata=%v", img.Meta)
			}
			palette := [4]color.NRGBA{{0, 0, 255, 255}, {255, 0, 0, 255}, {85, 0, 170, 255}, {170, 0, 85, 255}}
			// PNG roundtrip must retain straight alpha, including RGB at alpha 0.
			encoded, err := picsetgo.EncodePNG(img)
			if err != nil {
				t.Fatal(err)
			}
			pngImg, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for i, index := range indices {
				want := palette[colors[i]]
				want.A = tc.alpha[index]
				for _, decoded := range []image.Image{img, pngImg} {
					if got := color.NRGBAModel.Convert(decoded.At(i%4, i/4)); got != want {
						t.Fatalf("pixel %d=%v, want %v", i, got, want)
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode changed input")
			}
		})
	}
}

func TestDecodeAlphaDXTMultipleBlocksAndClippedEdges(t *testing.T) {
	for _, fourCC := range []string{"DXT3", "DXT5"} {
		t.Run(fourCC, func(t *testing.T) {
			var blocks []byte
			for _, c := range []uint16{0xf800, 0x07e0, 0x001f, 0xffff} {
				if fourCC == "DXT3" {
					blocks = append(blocks, buildDXT3Block(c, 0, [16]uint8{}, [16]uint8{15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15, 15})...)
				} else {
					blocks = append(blocks, buildDXT5Block(c, 0, [16]uint8{}, 255, 0, [16]uint8{})...)
				}
			}
			data := buildAlphaDDS(fourCC, 5, 5, blocks)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 5, 5) {
				t.Fatalf("bounds=%v", img.Bounds())
			}
			wantColors := [4]color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
			for y := 0; y < 5; y++ {
				for x := 0; x < 5; x++ {
					want := wantColors[(y/4)*2+x/4]
					if got := color.NRGBAModel.Convert(img.At(x, y)); got != want {
						t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
					}
				}
			}
			// All truncated prefixes, including an incomplete clipped block, fail.
			for end := 128; end < len(data); end++ {
				if img, err := (Decoder{}).Decode(data[:end]); err == nil || img != nil || !strings.Contains(err.Error(), "truncated") {
					t.Fatalf("prefix %d: image=%v error=%v", end, img, err)
				}
			}
		})
	}
}

func TestAlphaDXTConfigReadsOnlyHeader(t *testing.T) {
	for _, fourCC := range []string{"DXT2", "DXT3", "DXT4", "DXT5"} {
		data := buildAlphaDDS(fourCC, 3, 2, nil)
		cfg, err := DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", fourCC, err)
		}
		if cfg.Width != 3 || cfg.Height != 2 || cfg.ColorModel != color.NRGBAModel {
			t.Fatalf("%s config=%v", fourCC, cfg)
		}
		for end := 0; end < 128; end++ {
			if _, err := DecodeConfig(bytes.NewReader(data[:end])); err == nil {
				t.Fatalf("%s accepted header prefix %d", fourCC, end)
			}
		}
	}
}

func TestAlphaDXTRejectsInvalidDimensions(t *testing.T) {
	var maxDimension uint32 = ^uint32(0)
	for _, fourCC := range []string{"DXT3", "DXT5"} {
		for _, dims := range [][2]int{{0, 4}, {4, 0}, {100001, 1001}, {int(maxDimension), 4}} {
			data := buildAlphaDDS(fourCC, dims[0], dims[1], nil)
			if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("%s %v: image=%v error=%v", fourCC, dims, img, err)
			}
			if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
				t.Fatalf("%s config accepted %v", fourCC, dims)
			}
		}
	}
}
