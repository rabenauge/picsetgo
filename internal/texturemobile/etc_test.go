package texturemobile

import (
	"bytes"
	"encoding/hex"
	"testing"
)

// ETC reference pixels come from PVRTexToolCLI. EAC vectors were sampled
// with texelFetch on Mesa GLES 3 using an RGBA32F framebuffer, then mapped
// to the 8-bit preview range (including [-1,1] for signed channels).
func TestETCReferenceBlocks(t *testing.T) {
	for _, tc := range []struct {
		name          string
		format        Format
		block, pixels string
	}{
		{"individual", ETC1, "36b58fe0edab0123",
			"000400ff62eab7ff5e4df7ff6857ffff000400ff000400ff6857ffff6453fdff62eab7ff62eab7ff6453fdff6453fdff048c59ff048c59ff6453fdff6453fdff"},
		{"differential-flip", ETC1, "715f8ca77c2a764c",
			"8b72a4ff8b72a4ff8b72a4ff230a3cff5b4274ff5b4274ffc3aadcff230a3cff8c637cff8c637cff6a415aff6a415aff6a415aff805770ff764d66ff805770ff"},
		{"t", ETC2RGB, "0c5ab37e7862ca54",
			"4455aaffe45ca0ff4455aaffbb3377ffbb3377ffbb3377ffe45ca0ffbb3377ffe45ca0ff920a4eff4455aaff920a4eff4455aaff4455aaff920a4effe45ca0ff"},
		{"h", ETC2RGB, "7e078b6bdec39a87",
			"0156cdffffdc87ffffdc87ff0156cdff0156cdffffdc87ff0156cdffffdc87ffefbc67ff2176edff2176edff2176edffffdc87ff0156cdff0156cdff0156cdff"},
		{"planar", ETC2RGB, "85ae0db6b19da283",
			"08af2cff20b055ff39b07eff51b1a6ff348824ff4c894dff648976ff7c8a9eff5f621cff776245ff90636effa86396ff8b3b14ffa33b3dffbb3c66ffd33c8eff"},
		{"punch-differential", ETC2A1, "82756e65edab0123",
			"5a4941ff84736bff5a4941ff84736bff5a4941ff5a4941ff84736bff00000000945a5aff945a5aff000000000000000000000000000000000000000000000000"},
		{"punch-t", ETC2A1, "0c5ab37c7862ca54",
			"4455aaffe45ca0ff4455aaff000000000000000000000000e45ca0ff00000000e45ca0ff920a4eff4455aaff920a4eff4455aaff4455aaff920a4effe45ca0ff"},
		{"punch-h", ETC2A1, "7e078b69dec39a87",
			"0156cdffffdc87ffffdc87ff0156cdff0156cdffffdc87ff0156cdffffdc87ffefbc67ff000000000000000000000000ffdc87ff0156cdff0156cdff0156cdff"},
		{"punch-opaque", ETC2A1, "7e078b6bdec39a87",
			"0156cdffffdc87ffffdc87ff0156cdff0156cdffffdc87ff0156cdffffdc87ffefbc67ff2176edff2176edff2176edffffdc87ff0156cdff0156cdff0156cdff"},
		{"rgba", ETC2RGBA, "646e053977a5820c36b58fe0edab0123",
			"0004004c62eab7765e4df7826857ff4000040040000400826857ff406453fd4c62eab73462eab78e6453fd2e6453fd40048c592e048c59946453fd4c6453fd76"},
		{"alpha-constant", ETC2RGBA, "638f00000000000085ae0db6b19da283",
			"08af2c4b20b0554b39b07e4b51b1a64b3488244b4c894d4b6489764b7c8a9e4b5f621c4b7762454b90636e4ba863964b8b3b144ba33b3d4bbb3c664bd33c8e4b"},
		{"r11", EACR, "314e053977a5820c",
			"210000ff3d0000ff450000ff190000ff190000ff450000ff190000ff210000ff110000ff4d0000ff0d0000ff190000ff0d0000ff510000ff210000ff3d0000ff"},
		{"r11-zero-multiplier", EACR, "6109053977a5820c",
			"610000ff610000ff620000ff610000ff610000ff620000ff610000ff610000ff600000ff620000ff600000ff610000ff600000ff620000ff610000ff610000ff"},
		{"rg11", EACRG, "53a5a976109fa582a4c3053977a5820c",
			"8f8c00ff00b000ff67c800ff007400ff007400ff35c800ffb77400ffa38c00ff005c00ff00e000ffb70800ff357400ffb70800ff35ff00ff008c00ff00b000ff"},
		{"r11-signed", EACRSigned, "b1a5053977a5820c",
			"130000ff450000ff6d0000ff000000ff000000ff6d0000ff000000ff130000ff000000ff800000ff000000ff000000ff000000ff940000ff130000ff450000ff"},
		{"rg11-signed", EACRGSigned, "fa7a043977a5820c71a5a976109fa582",
			"6cff00ff808200ff8eff00ff5e9600ff5e9600ff8ed200ff5eff00ff6cff00ff6c9600ffaa9600ff34ff00ff5ed200ff34ff00ffb8d200ff6c9600ff809600ff"},
		{"h-reversed-endpoints", ETC2RGB, "09048b6bdec39a87",
			"065bd2ff1c2d1cff1c2d1cff065bd2ff065bd2ff1c2d1cff065bd2ff1c2d1cff061706ff1c71e8ff1c71e8ff1c71e8ff1c2d1cff065bd2ff065bd2ff065bd2ff"},
		{"punch-planar", ETC2A1, "85ae0db4b19da283",
			"08af2cff20b055ff39b07eff51b1a6ff348824ff4c894dff648976ff7c8a9eff5f621cff776245ff90636effa86396ff8b3b14ffa33b3dffbb3c66ffd33c8eff"},
		{"alpha-zero-multiplier", ETC2RGBA, "6109053977a5820c36b58fe0edab0123",
			"0004006162eab7615e4df7616857ff6100040061000400616857ff616453fd6162eab76162eab7616453fd616453fd61048c5961048c59616453fd616453fd61"},
		{"signed-reserved-base", EACRSigned, "802d053977a5820c",
			"000000ff010000ff030000ff000000ff000000ff030000ff000000ff000000ff000000ff050000ff000000ff000000ff000000ff130000ff000000ff010000ff"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src, err := hex.DecodeString(tc.block)
			if err != nil {
				t.Fatal(err)
			}
			want, err := hex.DecodeString(tc.pixels)
			if err != nil || len(want) != 64 {
				t.Fatalf("invalid reference pixels %q", tc.pixels)
			}
			var dst [16][4]byte
			decodeETC(tc.format, src, &dst)
			for i, got := range dst {
				if !bytes.Equal(got[:], want[4*i:4*i+4]) {
					t.Errorf("texel (%d,%d) = %x, want %x", i%4, i/4, got, want[4*i:4*i+4])
				}
			}
		})
	}
}
