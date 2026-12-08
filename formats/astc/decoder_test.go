package astc_test

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/astc"
)

func header(bx, by, w, h byte) []byte {
	return []byte{0x13, 0xab, 0xa1, 0x5c, bx, by, 1, w, 0, 0, h, 0, 0, 1, 0, 0}
}

func TestAllFootprintsAndCroppedBlocks(t *testing.T) {
	for _, size := range [][2]byte{{4, 4}, {5, 4}, {5, 5}, {6, 5}, {6, 6}, {8, 5}, {8, 6}, {8, 8}, {10, 5}, {10, 6}, {10, 8}, {10, 10}, {12, 10}, {12, 12}} {
		bx, by := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", bx, by), func(t *testing.T) {
			data := header(bx, by, bx+1, by+1)
			cfg, err := astc.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != int(bx+1) || cfg.Height != int(by+1) || cfg.ColorModel != color.NRGBAModel {
				t.Fatalf("DecodeConfig = %v, %v", cfg, err)
			}
			for i := byte(0); i < 4; i++ {
				data = append(data, 0xfc, 0xfd, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, i, i, 22, 22, 33, 33, 99, 99)
			}
			got, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < cfg.Height; y++ {
				for x := 0; x < cfg.Width; x++ {
					want := color.NRGBA{R: byte(x/int(bx) + 2*(y/int(by))), G: 22, B: 33, A: 99}
					if got.At(x, y) != want {
						t.Fatalf("At(%d,%d) = %v, want %v", x, y, got.At(x, y), want)
					}
				}
			}
		})
	}
}

func TestInvalidHeader(t *testing.T) {
	for _, mutate := range []func([]byte){
		func(b []byte) { b[0] = 0 }, func(b []byte) { b[4], b[5] = 4, 5 }, func(b []byte) { b[6] = 3 },
		func(b []byte) { b[7] = 0 }, func(b []byte) { b[13] = 2 }, func(b []byte) { b[9], b[12] = 255, 255 },
	} {
		h := header(4, 4, 4, 4)
		mutate(h)
		if _, err := astc.DecodeConfig(bytes.NewReader(h)); err == nil {
			t.Fatalf("accepted header %x", h)
		}
	}
}
func TestInvalidPayload(t *testing.T) {
	for _, payload := range []string{"", "00", "00000000000000000000000000000000", "fcffffffffffffff003c003c003c003c", "42600000000000000000000000000000", "fcfdffffffffffff000000000000000000"} {
		b, err := hex.DecodeString(payload)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := astc.Decode(bytes.NewReader(append(header(4, 4, 4, 4), b...))); err == nil {
			t.Fatalf("accepted payload %s", payload)
		}
	}
}
