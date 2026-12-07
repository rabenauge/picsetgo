package psd

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/openexr"
	_ "github.com/rabenauge/picsetgo/formats/radiance"
)

func sampleWords(values ...uint16) []byte {
	var data []byte
	for _, v := range values {
		data = binary.BigEndian.AppendUint16(data, v)
	}
	return data
}

func sampleFloats(values ...float32) []byte {
	var data []byte
	for _, v := range values {
		data = binary.BigEndian.AppendUint32(data, math.Float32bits(v))
	}
	return data
}

func TestCompositeModePixels(t *testing.T) {
	for _, tt := range []struct {
		name        string
		mode, depth int
		planes      [][]byte
		alpha       bool
		want        color.Color
		warning     bool
	}{
		{"grayscale with spot", 1, 8, [][]byte{{124}, {2}}, false, color.Gray{Y: 124}, false},
		{"gray16", 1, 16, [][]byte{sampleWords(0x4321)}, false, color.Gray16{Y: 0x4321}, false},
		{"duotone neutral plate", 8, 8, [][]byte{{93}}, false, color.Gray{Y: 93}, true},
		{"RGB with mask", 3, 8, [][]byte{{81}, {11}, {123}, {10}}, false, color.NRGBA{81, 11, 123, 255}, false},
		{"RGB16", 3, 16, [][]byte{sampleWords(321), sampleWords(9876), sampleWords(55555)}, false, color.NRGBA64{321, 9876, 55555, 65535}, false},
		{"CMYK complemented inks", 4, 8, [][]byte{{255}, {101}, {0}, {222}}, false, color.CMYK{0, 154, 255, 33}, true},
		{"CMYK with transparency", 4, 8, [][]byte{{255}, {100}, {0}, {128}, {128}}, true, color.NRGBA{128, 50, 0, 128}, true},
		{"CMYK16 with spot", 4, 16, [][]byte{sampleWords(65535), sampleWords(12345), sampleWords(2), sampleWords(65535), sampleWords(0)}, false, color.NRGBA64{65535, 12345, 2, 65535}, true},
		{"gray white matte", 1, 8, [][]byte{{127}, {128}}, true, color.NRGBA{0, 0, 0, 128}, false},
		{"RGB white matte", 3, 8, [][]byte{{191}, {127}, {255}, {128}}, true, color.NRGBA{128, 0, 255, 128}, false},
		{"fully opaque", 3, 8, [][]byte{{171}, {11}, {123}, {255}}, true, color.NRGBA{171, 11, 123, 255}, false},
		{"stored colors at zero alpha", 3, 8, [][]byte{{171}, {11}, {123}, {0}}, true, color.NRGBA{171, 11, 123, 0}, false},
		{"gray16 white matte", 1, 16, [][]byte{sampleWords(0xbfff), sampleWords(0x8000)}, true, color.NRGBA64{0x8000, 0x8000, 0x8000, 0x8000}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := header{width: 1, height: 1, mode: tt.mode, depth: tt.depth, channels: len(tt.planes)}
			img, warnings, err := render(h, tt.planes, nil, tt.alpha)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 0); got != tt.want {
				t.Fatalf("pixel = %#v, want %#v", got, tt.want)
			}
			if img.ColorModel() != modelFor(h, nil, tt.alpha) || (len(warnings) > 0) != tt.warning {
				t.Fatalf("model %v, warnings %v", img.ColorModel(), warnings)
			}
		})
	}
}

func TestBitmapPaddingAndIndexedColor(t *testing.T) {
	h := header{width: 9, height: 2, depth: 1, mode: 0, channels: 1}
	img, _, err := render(h, [][]byte{{0x80, 0xff, 0x7f, 0x00}}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		x, y int
		want uint8
	}{{0, 0, 0}, {1, 0, 255}, {8, 0, 0}, {0, 1, 255}, {1, 1, 0}, {8, 1, 255}} {
		if got := img.At(test.x, test.y).(color.Gray).Y; got != test.want {
			t.Errorf("bitmap (%d,%d) = %d, want %d", test.x, test.y, got, test.want)
		}
	}
	h = header{width: 2, height: 1, depth: 8, mode: 2, channels: 2}
	palette := make(color.Palette, 256)
	for i := range palette {
		palette[i] = color.NRGBA{A: 255}
	}
	palette[0], palette[1] = color.NRGBA{19, 23, 33, 255}, color.NRGBA{71, 12, 59, 0}
	planes := [][]byte{{1, 0}, {255, 69}}
	for _, alpha := range []bool{false, true} {
		img, _, err = render(h, planes, palette, alpha)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != palette[1] {
			t.Errorf("palette transparent pixel = %#v", got)
		}
		want := uint8(255)
		if alpha {
			want = 69
		}
		if got := img.At(1, 0); got != (color.NRGBA{19, 23, 33, want}) {
			t.Errorf("palette pixel = %#v", got)
		}
	}
}

func TestLabReference(t *testing.T) {
	// Pillow 11.1 / LittleCMS 2.16: ImageCms.createProfile("LAB") to
	// createProfile("sRGB"), relative colorimetric. Allow one 8-bit level
	// for rounding differences between the analytic and ICC transforms.
	for _, v := range [][6]byte{{128, 128, 128, 119, 119, 119}, {150, 150, 108, 167, 128, 177}, {80, 109, 155, 52, 81, 28}} {
		img, _, err := render(header{width: 1, height: 1, mode: 9, depth: 8, channels: 3}, [][]byte{{v[0]}, {v[1]}, {v[2]}}, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got := img.At(0, 0).(color.NRGBA)
		for c, s := range []byte{got.R, got.G, got.B} {
			if absDiff(int(s), int(v[3+c])) > 1 {
				t.Errorf("Lab %v: got %#v, want %v", v[:3], got, v[3:])
			}
		}
	}
	// The blue and red swatches in psd-tools' paired, Photoshop-authored
	// 4x4_16bit_{lab,rgb}.psd fixtures have the same colors in both modes.
	// Only individual numerical measurements are recorded here. Tolerance
	// of 1/255 covers Photoshop's profile conversion and gamut clipping.
	for _, v := range [][6]uint16{{0x30d2, 0xb449, 0x2aec, 0x09a2, 0, 0xb2af}, {0x8afb, 0xd0cb, 0xc5e1, 0xfffb, 0x001a, 0x0006}} {
		img, _, err := render(header{width: 1, height: 1, mode: 9, depth: 16, channels: 3}, [][]byte{sampleWords(v[0]), sampleWords(v[1]), sampleWords(v[2])}, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		got := img.At(0, 0).(color.NRGBA64)
		for c, s := range []uint16{got.R, got.G, got.B} {
			if absDiff(int(s), int(v[3+c])) > 257 {
				t.Errorf("Lab16 %x: got %#v, want %x", v[:3], got, v[3:])
			}
		}
		if got.B%257 == 0 && got.G%257 == 0 && got.R%257 == 0 {
			t.Errorf("Lab16 lost precision: %#v", got)
		}
	}
}

func absDiff(a, b int) int { return max(a-b, b-a) }

func TestNativeFloatAndPreview(t *testing.T) {
	nan := math.Float32frombits(0x7fc12345)
	src := [][]byte{sampleFloats(-2, 1.5, nan, 4), sampleFloats(4, .25, float32(math.Inf(1)), 4), sampleFloats(1, .5, -2, 4), sampleFloats(1, .5, 1, 0)}
	img, warnings, err := render(header{width: 4, height: 1, depth: 32, mode: 3, channels: 4}, src, nil, true)
	if err != nil || len(warnings) == 0 {
		t.Fatalf("HDR warnings/error = %v, %v", warnings, err)
	}
	hdr := img.(*FloatImage)
	if r, g, b, a := hdr.RGBAFloat32At(0, 0); r != -2 || g != 4 || b != 1 || a != 1 {
		t.Errorf("opaque HDR = %v,%v,%v,%v", r, g, b, a)
	}
	if r, g, b, a := hdr.RGBAFloat32At(1, 0); r != 2 || g != -.5 || b != 0 || a != .5 {
		t.Errorf("straight HDR = %v,%v,%v,%v", r, g, b, a)
	}
	if r, g, b, a := hdr.NativeRGBAFloat32At(1, 0); r != 1.5 || g != .25 || b != .5 || a != .5 {
		t.Errorf("stored HDR = %v,%v,%v,%v", r, g, b, a)
	}
	if r, g, _, _ := hdr.NativeRGBAFloat32At(2, 0); math.Float32bits(r) != math.Float32bits(nan) || !math.IsInf(float64(g), 1) {
		t.Errorf("non-finite storage = %v,%v", r, g)
	}
	if got := hdr.At(2, 0); got != (color.NRGBA64{A: 65535}) {
		t.Errorf("nonfinite preview = %#v", got)
	}
	if r, _, _, a := hdr.RGBAFloat32At(3, 0); r != 4 || a != 0 {
		t.Errorf("transparent pixel = %v, alpha %v", r, a)
	}
	if got := hdr.At(3, 0); got != (color.NRGBA64{}) {
		t.Errorf("transparent preview = %#v", got)
	}
	if _, _, _, a := hdr.NativeRGBAFloat32At(-1, 0); a != 0 {
		t.Error("out of bounds HDR has alpha")
	}
	gray, _, err := render(header{width: 1, height: 1, depth: 32, mode: 1, channels: 2}, [][]byte{sampleFloats(1), sampleFloats(.5)}, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	// Linear 1 -> Reinhard 0.5 -> sRGB 0.735357.
	if got := gray.At(0, 0); got != (color.NRGBA64{48192, 48192, 48192, 32768}) {
		t.Errorf("gray HDR preview = %#v", got)
	}
}

func TestCompositeHDRExports(t *testing.T) {
	// A one-pixel raw PSD storing RGB (4,2,1). Decode through the public
	// reader and run the actual encoders, which consume the structural HDR
	// interface through the picsetgo.Image wrapper.
	var d bytes.Buffer
	d.WriteString("8BPS")
	for _, v := range []any{uint16(1), [6]byte{}, uint16(3), uint32(1), uint32(1), uint16(32), uint16(3), [3]uint32{}, uint16(0)} {
		if err := binary.Write(&d, binary.BigEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	d.Write(sampleFloats(4, 2, 1))
	src, err := picsetgo.DecodeReader(&d)
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"openexr", "radiance", "xyze"} {
		t.Run(format, func(t *testing.T) {
			data, err := picsetgo.EncodeBytes(src, format, nil)
			if err != nil {
				t.Fatal(err)
			}
			got, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			r, g, b, a := got.Image.(interface {
				RGBAFloat32At(int, int) (float32, float32, float32, float32)
			}).RGBAFloat32At(0, 0)
			tol := 0.
			if format != "openexr" {
				tol = .05
			} // shared 8-bit RGBE/XYZE exponent
			if math.Abs(float64(r)-4) > tol || math.Abs(float64(g)-2) > tol || math.Abs(float64(b)-1) > tol || a != 1 {
				t.Errorf("native export = %v,%v,%v,%v", r, g, b, a)
			}
		})
	}
}

func TestOpenEXRPreservesAssociatedHDR(t *testing.T) {
	// Stored over white with alpha 1/4. The straight colors are -1, 7 and 2.
	src := [][]byte{sampleFloats(.5), sampleFloats(2.5), sampleFloats(1.25), sampleFloats(.25)}
	img, _, err := render(header{width: 1, height: 1, mode: modeRGB, depth: 32, channels: 4}, src, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: img}, "openexr", nil)
	if err != nil {
		t.Fatal(err)
	}
	exr, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, a := exr.Image.(interface {
		RGBAFloat32At(int, int) (float32, float32, float32, float32)
	}).RGBAFloat32At(0, 0)
	if r != -.25 || g != 1.75 || b != .5 || a != .25 {
		t.Errorf("associated EXR = %g,%g,%g,%g", r, g, b, a)
	}
}
