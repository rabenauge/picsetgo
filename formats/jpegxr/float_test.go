package jpegxr

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestFloatReferencePixels(t *testing.T) {
	for _, tc := range []struct {
		name     string
		half     bool
		channels int
	}{
		{"grayhalf", true, 1},
		{"grayfloat", false, 1},
		{"rgbhalf", true, 3},
		{"rgbfloat96", false, 3},
		{"rgbahalf-planar", true, 4},
		{"rgbahalf-interleaved", true, 4},
		{"rgbahalf-lossy", true, 4},
		{"rgbafloat-planar", false, 4},
		{"rgbafloat-interleaved", false, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := fixtureBytes(t, tc.name+".jxr")
			got, err := Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			native, ok := got.(*picsetgo.Image).Image.(*FloatImage)
			if !ok || native.Rect.Dx() != 19 || native.Rect.Dy() != 13 ||
				native.Channels != tc.channels || native.Premultiplied {
				t.Fatalf("unexpected float output %#v", got)
			}
			c, err := DecodeConfig(bytes.NewReader(data))
			if err != nil || c.Width != 19 || c.Height != 13 || c.ColorModel != color.NRGBA64Model {
				t.Fatalf("config = %v, %v", c, err)
			}
			want := fixtureBytes(t, tc.name+"-reference.raw")
			sampleSize := 4
			if tc.half {
				sampleSize = 2
			}
			if len(want) != len(native.Pix)*sampleSize {
				t.Fatalf("unexpected sample counts got %d, reference %d bytes", len(native.Pix), len(want))
			}
			for i, sample := range native.Pix {
				value := math.Float32bits(sample)
				if tc.half {
					if halfBits := testFloat32ToHalf(value); halfBits != uint32(binary.LittleEndian.Uint16(want[2*i:])) {
						t.Fatalf("sample %d = %g (half %#x), reference %#x", i, sample, halfBits, binary.LittleEndian.Uint16(want[2*i:]))
					}
				} else if value != binary.LittleEndian.Uint32(want[4*i:]) {
					t.Fatalf("sample %d = %g (%#x), reference %#x", i, sample, value, binary.LittleEndian.Uint32(want[4*i:]))
				}
			}
		})
	}
}

// The HALF test inputs are representable exactly. Recover the expected bit
// fields independently from the expanded float32 values.
func testFloat32ToHalf(value uint32) uint32 {
	sign := value >> 16 & 0x8000
	exp := int(value>>23&0xff) - 127
	fraction := value & 0x7fffff
	switch {
	case exp == 128:
		return sign | 0x7c00 | fraction>>13
	case exp >= -14:
		return sign | uint32(exp+15)<<10 | fraction>>13
	case exp >= -24:
		return sign | (fraction|1<<23)>>(-exp-1)
	default:
		return sign
	}
}

func TestFloatNativeAlpha(t *testing.T) {
	src, err := (Decoder{}).Decode(fixtureBytes(t, "rgbahalf-planar.jxr"))
	if err != nil {
		t.Fatal(err)
	}
	img := src.Image.(*FloatImage)
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			r, g, b, a := img.NativeRGBAFloat32At(x, y)
			pR, pG, pB, pA := img.RGBAFloat32At(x, y)
			if pR != r*a || pG != g*a || pB != b*a || pA != a {
				t.Fatalf("associated samples mismatch at (%d, %d)", x, y)
			}
		}
	}
}
