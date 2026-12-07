package iff

import (
	"bytes"
	"context"
	"encoding/binary"
	"image/color"
	"testing"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
)

// Literal ModeIDs from graphics/displayinfo.h, published in the AmigaOS
// Display Database documentation: https://wiki.amigaos.net/wiki/Display_Database.
// SUPER_KEY is 0x8020, including HIRES; the profile overrides old monitor bits.
func TestIndexedEncoderDisplayModeIDs(t *testing.T) {
	for _, tc := range []struct {
		mode      string
		pal, ntsc uint32
	}{
		{"ocs-indexed", 0x21000, 0x11000},
		{"ocs-hires-indexed", 0x29000, 0x19000},
		{"ocs-ehb", 0x21080, 0x11080},
		{"ecs-superhires-indexed", 0x29020, 0x19020},
		{"aga-indexed", 0x21000, 0x11000},
		{"aga-hires-indexed", 0x29000, 0x19000},
		{"aga-superhires-indexed", 0x29020, 0x19020},
	} {
		for _, standard := range []string{"pal", "ntsc"} {
			for _, laced := range []bool{false, true} {
				for _, oldMode := range []uint32{0, 0x598a4} {
					t.Run(tc.mode+"/"+standard, func(t *testing.T) {
						p := planar.Profile{ModeID: tc.mode, VideoStandard: standard, Interlaced: laced}
						r := planar.Raster{Width: 1, Height: 1, Indices: []byte{0}, Palette: []color.NRGBA{{A: 255}}, CAMG: oldMode}
						var out bytes.Buffer
						if err := EncodeIndexedContext(context.Background(), &out, r, p, "none"); err != nil {
							t.Fatal(err)
						}
						want := tc.pal
						if standard == "ntsc" {
							want = tc.ntsc
						}
						if laced {
							want |= 4
						}
						data := out.Bytes()
						found := false
						for pos := 12; pos+8 <= len(data); {
							n := int(binary.BigEndian.Uint32(data[pos+4 : pos+8]))
							if string(data[pos:pos+4]) == "CAMG" {
								got := binary.BigEndian.Uint32(data[pos+8 : pos+12])
								if got != want {
									t.Errorf("CAMG = %#x, want %#x (source %#x, interlaced %v)", got, want, oldMode, laced)
								}
								found = true
							}
							pos += 8 + n + n%2
						}
						if !found {
							t.Fatal("missing CAMG")
						}
					})
				}
			}
		}
	}
}
