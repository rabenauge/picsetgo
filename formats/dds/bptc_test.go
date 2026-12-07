package dds

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"os"
	"testing"
)

// Independent block oracles generated using bcdec at commit
// 80859ed3b7afb1c527a2a99d70c61457bea72d0c. The fixed vectors cover every
// BC6H/BC7 mode, reserved modes, signed/HDR values and alpha.
func TestBPTCReferenceBlocks(t *testing.T) {
	raw, err := os.ReadFile("testdata/bptc-bcdec.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		Name   string `json:"name"`
		Format uint32 `json:"dxgi"`
		Block  string `json:"block"`
		Output string `json:"output"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	for _, v := range vectors {
		t.Run(v.Name, func(t *testing.T) {
			block, err := hex.DecodeString(v.Block)
			if err != nil {
				t.Fatal(err)
			}
			want, err := hex.DecodeString(v.Output)
			if err != nil {
				t.Fatal(err)
			}
			data := buildDX10DDS(4, 4, v.Format, 1, block)
			decoded, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.ColorModel != decoded.ColorModel() || cfg.Width != 4 || cfg.Height != 4 {
				t.Fatalf("config=%v err=%v, output model %T", cfg, err, decoded.Image)
			}
			switch img := decoded.Image.(type) {
			case *FloatImage:
				if len(want) != 2*len(img.Pix) {
					t.Fatal("wrong BC6H sample count")
				}
				for i, half := range img.Pix {
					if expected := binary.BigEndian.Uint16(want[i*2:]); half != expected {
						t.Fatalf("half %d = %04x, want %04x", i, half, expected)
					}
				}
			case *image.NRGBA:
				if v.Format != 98 || !bytes.Equal(img.Pix, want) {
					t.Fatalf("BC7 pixel bytes = %x, want %x", img.Pix, want)
				}
				// The same stored RGB codes apply in sRGB; only the
				// colour-space metadata changes.
				binary.LittleEndian.PutUint32(data[128:], 99)
				srgb, err := (Decoder{}).Decode(data)
				if err != nil {
					t.Fatal(err)
				}
				if srgb.Meta["sRGB"] != true || !bytes.Equal(srgb.Image.(*image.NRGBA).Pix, want) {
					t.Fatal("BC7 sRGB samples or metadata differ")
				}
			default:
				t.Fatalf("unexpected image type %T", img)
			}
		})
	}
}

func TestBC7PremultipliedAlpha(t *testing.T) {
	block, err := hex.DecodeString("40833e917513007f1132547698badcfe")
	if err != nil {
		t.Fatal(err)
	}
	img, err := (Decoder{}).Decode(buildDX10DDS(4, 4, 98, 2, block))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.NRGBA{}) {
		t.Fatalf("zero-alpha pixel %v", got)
	}
	if got := img.At(1, 0); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 16}) {
		t.Fatalf("associated pixel %v", got)
	}
}
