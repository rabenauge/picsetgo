package pvr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestPowerWideUnorm16(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		meta := make([]byte, 15)
		order.PutUint32(meta, 0x03525650)
		order.PutUint32(meta[4:], 3)
		order.PutUint32(meta[8:], 3)
		meta[12], meta[13] = 1, 2
		pixels := make([]byte, 32)
		for i, v := range []uint16{0, 0x8001, 0x1234, 0xabcd} {
			order.PutUint16(pixels[24+i*2:], v)
		}
		// alpha, blue, red, green in file order.
		b := pvr3Sample(order, 0x1010101067726261, 2, 2, meta, pixels)
		order.PutUint32(b[20:], 4)
		cfg, err := DecodeConfig(bytes.NewReader(b[:52]))
		if err != nil || cfg.ColorModel != color.NRGBA64Model {
			t.Fatalf("config %v, %v", cfg, err)
		}
		img, err := (Decoder{}).Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != (color.NRGBA64{R: 0x1234, G: 0xabcd, B: 0x8001, A: 0}) {
			t.Errorf("%v sample %v", order, got)
		}
	}
}

func TestPowerWideUnormAlpha(t *testing.T) {
	for _, tc := range []struct {
		l, a uint16
		srgb bool
		want uint16
	}{{0x1234, 0, false, 0}, {0x4000, 0x8000, false, 0x8000}, {0x7000, 0x8000, true, 39479}, {0x8000, 0xffff, false, 0x8000}} {
		b := pvr3Sample(binary.LittleEndian, 0x10100000616c, 1, 1, nil, []byte{byte(tc.l), byte(tc.l >> 8), byte(tc.a), byte(tc.a >> 8)})
		b[4], b[20] = 2, 4
		if tc.srgb {
			b[16] = 1
		}
		img, err := (Decoder{}).Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != (color.NRGBA64{R: tc.want, G: tc.want, B: tc.want, A: tc.a}) {
			t.Errorf("%#v got %v", tc, got)
		}
	}
}

func TestPowerWideFloat(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, tc := range []struct {
			channels uint64
			words    []uint32
			size     int
			want     [4]float32
		}{
			{0x101000006772, []uint32{1, 0xc500}, 2, [4]float32{0x1p-24, -5, 0, 1}},
			{0x1010101000000000 | 0x61626772, []uint32{0x4000, 0xbc00, 0x4400, 0x3800}, 2, [4]float32{2, -1, 4, 0.5}},
			{0x2000000072, []uint32{math.Float32bits(1.0001)}, 4, [4]float32{1.0001, 0, 0, 1}},
			{0x20202000626772, []uint32{math.Float32bits(0x1p-149), math.Float32bits(3), math.Float32bits(-8)}, 4, [4]float32{0x1p-149, 3, -8, 1}},
		} {
			body := make([]byte, tc.size*len(tc.words))
			for i, v := range tc.words {
				if tc.size == 2 {
					order.PutUint16(body[i*2:], uint16(v))
				} else {
					order.PutUint32(body[i*4:], v)
				}
			}
			b := pvr3Sample(order, tc.channels, 1, 1, nil, body)
			order.PutUint32(b[20:], 12)
			if n := len(body); n > 8 {
				if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: n - 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
					t.Errorf("native float storage %d: %v", n, err)
				}
				if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: n}); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := DecodeConfig(bytes.NewReader(b[:52]))
			if err != nil || cfg.ColorModel != color.NRGBA64Model {
				t.Fatalf("config %v, %v", cfg, err)
			}
			img, err := (Decoder{}).Decode(b)
			if err != nil {
				t.Fatal(err)
			}
			clear(b)
			p := img.Image.(interface {
				RGBAFloat32At(int, int) (float32, float32, float32, float32)
			})
			r, g, bl, a := p.RGBAFloat32At(0, 0)
			if got := [4]float32{r, g, bl, a}; got != tc.want {
				t.Errorf("float %#x %v got %v, want %v", tc.channels, order, got, tc.want)
			}
			if r, g, bl, a = p.RGBAFloat32At(1, 0); r != 0 || g != 0 || bl != 0 || a != 0 {
				t.Errorf("out-of-bounds sample %g %g %g %g", r, g, bl, a)
			}
		}
	}
}

func TestPowerWideFloatAlpha(t *testing.T) {
	for _, premul := range []bool{false, true} {
		for _, alpha := range []float32{0.5, 0, float32(math.NaN()), float32(math.Inf(1))} {
			r, g := float32(1), float32(4)
			if premul {
				r, g = 0.5, 2
			}
			data := pvr3Sample(binary.LittleEndian, 0x2020202061626772, 1, 1, nil, make([]byte, 16))
			data[20] = 12
			if premul {
				data[4] = 2
			}
			for i, v := range []float32{r, g, 0, alpha} {
				binary.LittleEndian.PutUint32(data[52+4*i:], math.Float32bits(v))
			}
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			want := color.NRGBA64{}
			if alpha == 0.5 {
				want = color.NRGBA64{R: 34906, G: 65013, A: 32768}
				p := img.Image.(interface {
					RGBAFloat32At(int, int) (float32, float32, float32, float32)
					PremultipliedRGBAFloat32At(int, int) (float32, float32, float32, float32)
				})
				if r, g, _, a := p.RGBAFloat32At(0, 0); r != 1 || g != 4 || a != 0.5 {
					t.Errorf("straight %v %v %v", r, g, a)
				}
				if r, g, _, a := p.PremultipliedRGBAFloat32At(0, 0); r != 0.5 || g != 2 || a != 0.5 {
					t.Errorf("associated %v %v %v", r, g, a)
				}
			}
			if got := img.At(0, 0); got != want {
				t.Errorf("premultiplied %t alpha %v preview %v, want %v", premul, alpha, got, want)
			}
		}
	}
}

func TestPowerWideRejectsInvalidFormats(t *testing.T) {
	for _, tc := range []struct {
		id          uint64
		channelType uint32
	}{{0x2000000072, 4}, {0x1000000072, 13}, {0x201000006772, 12}, {0x1000000072, 5}, {0x101000007272, 4}, {0x10100000726c, 4}, {0x1000000064, 4}} {
		b := pvr3Sample(binary.LittleEndian, tc.id, 1, 1, nil, make([]byte, 16))
		b[20] = byte(tc.channelType)
		if _, err := (Decoder{}).Decode(b); err == nil {
			t.Errorf("accepted %#x type %d", tc.id, tc.channelType)
		}
	}
}

func TestPowerWideFloatOrientationAndSRGB(t *testing.T) {
	// Two luminance-alpha half texels, stored right to left in sRGB.
	meta := []byte{'P', 'V', 'R', 3, 3, 0, 0, 0, 3, 0, 0, 0, 1, 0, 0}
	b := pvr3Sample(binary.LittleEndian, 0x10100000616c, 2, 1, meta, []byte{0, 0, 0, 0, 0, 0x38, 0, 0x38})
	b[16], b[20] = 1, 12
	img, err := (Decoder{}).Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	raw := img.Image.(*FloatImage)
	r, g, bl, a := raw.NativeRGBAFloat32At(0, 0)
	if [4]float32{r, g, bl, a} != [4]float32{0.5, 0.5, 0.5, 0.5} {
		t.Fatalf("native sample %v %v %v %v", r, g, bl, a)
	}
	r, g, bl, a = raw.RGBAFloat32At(0, 0)
	if math.Abs(float64(r)-0.21404114) > 1e-7 || g != r || bl != r || a != 0.5 {
		t.Errorf("linear sample %v %v %v %v", r, g, bl, a)
	}
	if got := raw.At(1, 0); got != (color.NRGBA64{}) {
		t.Errorf("transparent pixel %v", got)
	}
}
