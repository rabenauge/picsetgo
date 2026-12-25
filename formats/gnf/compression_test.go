package gnf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func compress(t *testing.T, src image.Image, codec string, mips int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := (Encoder{}).Encode(&b, &picsetgo.Image{Image: src}, &EncodeOptions{Compression: codec, Mipmaps: mips}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestBCExport(t *testing.T) {
	src := image.NewNRGBA(image.Rect(-2, 3, 33, 40))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	src.SetNRGBA(32, 39, color.NRGBA{255, 0, 0, 255})
	for _, tt := range []struct {
		codec      string
		id, number uint32
		step       int
	}{{"BC1", 35, 9, 8}, {"bc2", 36, 9, 16}, {"bc3", 37, 9, 16}, {"bc4", 38, 0, 8}, {"bc5", 39, 0, 16}, {"bc6h", 40, 0, 16}, {"bc6h-sf16", 40, 1, 16}, {"bc7", 41, 9, 16}} {
		t.Run(tt.codec, func(t *testing.T) {
			b := compress(t, src, tt.codec, 2)
			get := binary.LittleEndian.Uint32
			if get(b[20:]) != (tt.number<<26|tt.id<<20|8) || get(b[32:]) != 63<<13 || len(b) != 256+(256+64+64)*tt.step || int(get(b[44:])) != len(b)-256 {
				t.Fatalf("bad descriptor %x size %d", b[:48], len(b))
			}
			for i := range 3 {
				v, err := DecodeTexture(bytes.NewReader(b), 0, i)
				if err != nil {
					t.Fatal(err)
				}
				if v.Bounds().Size() != image.Pt(35>>i, 37>>i) {
					t.Fatal(v.Bounds())
				}
				if tt.id == 40 {
					r, _, _, _ := v.Image.(*FloatImage).RGBAFloat32At(0, 0)
					if math.Abs(float64(r)-1) > 0.05 {
						t.Fatal(r)
					}
				} else {
					c := v.At(0, 0).(color.NRGBA)
					if c.R < 250 || c.A < 250 || tt.id == 38 && c.G != 0 || tt.id == 39 && c.B != 0 {
						t.Fatal(c)
					}
					if i == 0 && tt.id != 38 {
						p := v.At(34, 36).(color.NRGBA)
						if p.R < 250 || p.G > 5 || p.B > 5 {
							t.Fatal("edge", p)
						}
					}
				}
			}
		})
	}
}

func TestBCAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		src.SetNRGBA(i%4, i/4, color.NRGBA{255, 0, 0, byte(i * 17)})
	}
	for _, codec := range []string{"bc1", "bc2", "bc3", "bc7"} {
		b := compress(t, src, codec, 0)
		img, err := Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		for i := range 16 {
			c := img.At(i%4, i/4).(color.NRGBA)
			want := i * 17
			tol := map[string]int{"bc1": 0, "bc2": 0, "bc3": 19, "bc7": 4}[codec]
			if codec == "bc1" {
				want = 0
				if i >= 8 {
					want = 255
				}
			}
			if int(c.A) < want-tol || int(c.A) > want+tol || want > 0 && c.R < 250 {
				t.Errorf("%s pixel %d: %v", codec, i, c)
			}
		}
	}
}

func TestBC6HLinearHDR(t *testing.T) {
	src := &FloatImage{Rect: image.Rect(0, 0, 4, 4), Pix: make([]uint16, 48)}
	for i := range 16 {
		copy(src.Pix[3*i:], []uint16{0x4400, 0xbc00, 0x3800})
	}
	data := compress(t, src, "bc6h-sf16", 2)
	for i := range 3 {
		v, err := DecodeTexture(bytes.NewReader(data), 0, i)
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := v.Image.(*FloatImage).RGBAFloat32At(0, 0)
		if r < 3.85 || r > 4.15 || g < -1.05 || g > -0.95 || b < 0.475 || b > 0.525 {
			t.Fatal(i, r, g, b)
		}
	}
}

func TestInvalidCompression(t *testing.T) {
	var b bytes.Buffer
	err := (Encoder{}).Encode(&b, &picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 1, 1))}, &EncodeOptions{Compression: "bc8"})
	if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || b.Len() != 0 {
		t.Fatal(err, b.Len())
	}
}

func TestBC6HLinear16BitInput(t *testing.T) {
	src := image.NewGray16(image.Rect(0, 0, 1, 1))
	src.SetGray16(0, 0, color.Gray16{Y: 128})
	var out bytes.Buffer
	if err := (Encoder{}).Encode(&out, &picsetgo.Image{Image: src}, &EncodeOptions{Compression: "bc6h", SRGB: new(false)}); err != nil {
		t.Fatal(err)
	}
	img, err := Decode(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	r, _, _, _ := img.(*FloatImage).RGBAFloat32At(0, 0)
	if r < 0.0019 || r > 0.002 {
		t.Fatal(r)
	}
}

func TestBCDataMipIgnoresAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 0})
	src.SetNRGBA(1, 0, color.NRGBA{0, 255, 255, 255})
	b := compress(t, src, "bc5", 1)
	mip, err := DecodeTexture(bytes.NewReader(b), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if c := mip.At(0, 0); c != (color.NRGBA{128, 128, 0, 255}) {
		t.Fatal(c)
	}
}

func TestBC7IndependentAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		src.SetNRGBA(i%4, i/4, color.NRGBA{byte((i + 1) % 4 * 85), 0, 255, byte((i/4 + 1) % 4 * 85)})
	}
	b := compress(t, src, "bc7", 0)
	if b[256]&63 != 32 {
		t.Fatal("expected BC7 mode 5")
	}
	img, err := Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 16 {
		want := src.NRGBAAt(i%4, i/4)
		got := img.At(i%4, i/4).(color.NRGBA)
		if math.Abs(float64(got.R)-float64(want.R)) > 2 || math.Abs(float64(got.A)-float64(want.A)) > 2 {
			t.Fatal(i, got, want)
		}
	}
}
