package dds

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func FuzzDecodeDDS(f *testing.F) {
	f.Add([]byte("DDS "))
	f.Add(buildDXT1DDS(4, 4, buildDXT1Block(0xf800, 0x001f, [16]uint8{0, 1, 2, 3})))
	f.Add(buildAlphaDDS("DXT3", 3, 2, buildDXT3Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3}, [16]uint8{0, 5, 10, 15})))
	for _, endpoints := range [][2]byte{{200, 10}, {10, 200}, {77, 77}} {
		f.Add(buildAlphaDDS("DXT5", 3, 2, buildDXT5Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3}, endpoints[0], endpoints[1], [16]uint8{0, 1, 2, 3, 4, 5, 6, 7})))
	}
	f.Add(buildDDS(1, 1, 32, 0xff0000, 0xff00, 0xff, 0xff000000, []byte{0, 0, 255, 128}))
	f.Add(buildDX10DDS(4, 1, 71, 0, buildDXT1Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3})))
	f.Add(buildDX10DDS(4, 1, 75, 1, buildDXT3Block(0x001f, 0xf800, [16]uint8{0, 1, 2, 3}, [16]uint8{0, 5, 10, 15})))
	for _, alphaMode := range []uint32{0, 1, 2, 3} {
		f.Add(buildDX10DDS(4, 1, 77, alphaMode, buildDXT5Block(0x4104, 0, [16]uint8{}, 128, 0, [16]uint8{0, 1, 6, 7})))
	}
	f.Add(buildDX10DDS(4, 1, 78, 1, nil)[:147])
	for _, format := range []uint32{80, 81, 83, 84, 95, 96, 98, 99} {
		block := [16]byte{0x40, 0x83, 0x3e, 0x91, 0x75, 0x13, 0x00, 0x7f}
		f.Add(buildDX10DDS(4, 3, format, 1, block[:]))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<20 {
			t.Skip()
		}
		// Keep fuzz allocations small independently of production limits.
		if len(data) >= 20 {
			w := uint64(binary.LittleEndian.Uint32(data[16:20]))
			h := uint64(binary.LittleEndian.Uint32(data[12:16]))
			if w*h > 4096 {
				t.Skip()
			}
		}
		original := bytes.Clone(data)
		cfg, configErr := DecodeConfig(bytes.NewReader(data))
		img, err := (Decoder{}).Decode(data)
		if !bytes.Equal(data, original) {
			t.Fatal("decode changed input")
		}
		if err != nil {
			if img != nil {
				t.Fatal("decoder returned an image with an error")
			}
			return
		}
		if configErr != nil {
			t.Fatalf("decode succeeded but config failed: %v", configErr)
		}
		if img == nil || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
			t.Fatal("decoded image disagrees with configuration")
		}
		if img.ColorModel() != cfg.ColorModel {
			t.Fatal("decoded color model disagrees with configuration")
		}
	})
}
