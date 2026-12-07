package degas

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestDEGASMediumResolutionLayouts(t *testing.T) {
	screen := make([]byte, 32000)
	// Interleaved words: two planes per group of sixteen pixels.
	for offset, value := range map[int]byte{1: 1, 2: 0x80, 4: 0x80, 160: 0x40, 31997: 1, 31999: 1} {
		screen[offset] = value
	}
	planar := make([]byte, 32000)
	// Compressed layout: two consecutive 80-byte planes per row.
	for offset, value := range map[int]byte{1: 1, 80: 0x80, 2: 0x80, 160: 0x40, 31919: 1, 31999: 1} {
		planar[offset] = value
	}
	palette := []uint16{0, 0x0700, 0x0070, 0x0007}
	for _, tc := range []struct {
		name              string
		compressed, elite bool
		body              []byte
	}{
		{"PI2", false, false, screen},
		{"PI2 Elite trailer", false, true, screen},
		{"PC2", true, false, packBits(planar)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := makeDegasImage(1, tc.compressed, palette, tc.body)
			if tc.elite {
				data = append(data, bytes.Repeat([]byte{0xff}, 32)...)
			}
			original := bytes.Clone(data)
			img, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds() != image.Rect(0, 0, 640, 200) {
				t.Fatalf("bounds=%v", img.Bounds())
			}
			if img.Meta["resolution"] != "medium" || img.Meta["planes"] != 2 || img.Meta["compressed"] != tc.compressed {
				t.Fatalf("metadata=%v", img.Meta)
			}
			special := map[image.Point]color.NRGBA{
				{0, 0}: {0, 255, 0, 255}, {15, 0}: {255, 0, 0, 255}, {16, 0}: {255, 0, 0, 255},
				{1, 1}: {255, 0, 0, 255}, {639, 199}: {0, 0, 255, 255},
			}
			for y := 0; y < 200; y++ {
				for x := 0; x < 640; x++ {
					want, ok := special[image.Pt(x, y)]
					if !ok {
						want = color.NRGBA{A: 255}
					}
					if got := color.NRGBAModel.Convert(img.Image.At(x, y)); got != want {
						t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
					}
				}
			}
			if !bytes.Equal(data, original) {
				t.Fatal("Decode mutated input")
			}
		})
	}
}

func TestDEGASHighResolutionPolarityAndEdges(t *testing.T) {
	screen := make([]byte, 32000)
	screen[0] = 0x80
	screen[79] = 1
	screen[80] = 0x40
	screen[31999] = 1
	for _, compressed := range []bool{false, true} {
		for _, inverse := range []bool{false, true} {
			t.Run(fmt.Sprintf("compressed=%v/inverse=%v", compressed, inverse), func(t *testing.T) {
				body := screen
				if compressed {
					body = packBits(screen)
				}
				paletteFlag := uint16(0)
				if inverse {
					paletteFlag = 1
				}
				img, err := (Decoder{}).Decode(makeDegasImage(2, compressed, []uint16{paletteFlag}, body))
				if err != nil {
					t.Fatal(err)
				}
				if img.Bounds() != image.Rect(0, 0, 640, 400) {
					t.Fatalf("bounds=%v", img.Bounds())
				}
				for y := 0; y < 400; y++ {
					for x := 0; x < 640; x++ {
						set := (x == 0 && y == 0) || (x == 639 && y == 0) || (x == 1 && y == 1) || (x == 639 && y == 399)
						want := color.NRGBA{A: 255}
						if set != inverse {
							want = color.NRGBA{255, 255, 255, 255}
						}
						if got := color.NRGBAModel.Convert(img.Image.At(x, y)); got != want {
							t.Fatalf("pixel(%d,%d)=%v, want %v", x, y, got, want)
						}
					}
				}
			})
		}
	}
}

func TestPackBitsPacketBoundariesAndNoOps(t *testing.T) {
	literal := append([]byte{0x7f}, bytes.Repeat([]byte{0x42}, 127)...)
	literal = append(literal, 0xa5)
	literalWant := append(bytes.Repeat([]byte{0x42}, 127), 0xa5)
	for _, tc := range []struct {
		name          string
		encoded, want []byte
	}{
		{"maximum literal", literal, literalWant},
		{"maximum repeat", []byte{0x81, 0xa5}, bytes.Repeat([]byte{0xa5}, 128)},
		{"minimum literal", []byte{0, 0x80}, []byte{0x80}},
		{"minimum repeat", []byte{0xff, 0x81}, []byte{0x81, 0x81}},
		{"no ops between packets", []byte{0x80, 0, 0xaa, 0x80, 0xff, 0xbb, 0x80, 1, 0xcc, 0xdd}, []byte{0xaa, 0xbb, 0xbb, 0xcc, 0xdd}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := bytes.Clone(tc.encoded)
			got := make([]byte, len(tc.want))
			if err := unpackPackBits(tc.encoded, got); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("decoded=%x, want %x", got, tc.want)
			}
			if !bytes.Equal(tc.encoded, original) {
				t.Fatal("unpackPackBits mutated input")
			}
		})
	}
}

func TestDEGASRejectsIncompleteCompressedStreams(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    []byte
		message string
	}{
		{"literal missing data", []byte{0}, "literal overruns input"},
		{"short maximum literal", append([]byte{0x7f}, make([]byte, 127)...), "literal overruns input"},
		{"repeat missing value", []byte{0x81}, "repeat missing byte"},
		{"only no ops", []byte{0x80, 0x80}, "output too short"},
		{"incomplete screen", []byte{0xff, 0}, "output too short"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(makeDegasImage(0, true, nil, tc.body))
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("error=%q, want %q", err, tc.message)
			}
		})
	}
}

func TestDEGASRejectsMalformedFiles(t *testing.T) {
	valid := makeDegasImage(0, false, nil, make([]byte, 32000))
	badResolution := bytes.Clone(valid)
	badResolution[1] = 3
	for name, data := range map[string][]byte{
		"empty":                    nil,
		"short header":             valid[:33],
		"short screen":             valid[:len(valid)-1],
		"incomplete Elite trailer": append(bytes.Clone(valid), make([]byte, 31)...),
		"invalid resolution":       badResolution,
		"compressed header only":   makeDegasImage(0, true, nil, nil),
	} {
		t.Run(name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(data)
			if err == nil || img != nil {
				t.Fatalf("Decode=(%v, %v), want nil image and error", img, err)
			}
		})
	}
}
