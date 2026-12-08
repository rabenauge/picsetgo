package basiscodec

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"testing"
)

// One block from each LDR mode, decoded with basist::unpack_uastc from KTX-Software 4.4.2.
var uastcReferenceBlocks = [...]struct{ block, rgba string }{
	{"8166644cff9f81993caafaff0c1b7aba", "7bec64ff78e83dff7ef29bff7ef29bff7ef29bff82f9daff82f9daff82f9daff80f5b6ff76e319ff7ff4a7ff77e525ff7ef29bff7bed70ff7ef29bff7ff4a7ff"}, // Mode 0
	{"35622032735158f2e9d36e75a2d2cf62", "949d7cff99c24fff99c24fff918b92ff949d7cff99c24fff96b065ff99c24fff96b065ff949d7cff949d7cff949d7cff99c24fff949d7cff96b065ff918b92ff"}, // Mode 1
	{"1dd99503ba061a254961f2c3855b400f", "11dd33ffdd2244ffb9546fff0cb724ff026807ff8899aaffd13252ff078e15ff09a41dffd13252ffac677fff09a41dff09a41dffd13252ffdd2244ff078e15ff"}, // Mode 2
	{"e32947e6f25f26d9e346f0bec3668ec5", "9ca265ff2ed117ff3e26b1ffab3d7cff63ba3dff2ed117ff5c178bffd11774ff2ed117ff63ba3dff3e26b1ff826583ff9ca265ff63ba3dff0045ffffd11774ff"}, // Mode 3
	{"5348abbe77a39875f408d08fab82cc8f", "619a4effa4e584ff417534ff84c16affa4e584ff84c16aff84c16affff0d3aff619a4effbf0f54ffff0d3affff0d3affbf0f54ff7b1170ffbf0f54ff7b1170ff"}, // Mode 4
	{"4b1307e924739ad432605a8dc18bf4e9", "74633dff903249ff903249ff579731ff6a7639ff579731ff7d5341ff608635ff874245ff579731ff903249ff6a7639ff4ea72dff7d5341ff6a7639ff6a7639ff"}, // Mode 5
	{"9b337ffff85b02a36f200c6dc89a923e", "9f96d0ffb84aadff87dff1ffb84aadff87dff1ff87dff1ff9f96d0ffb84aadff87dff1ff87dff1ffb84aadff9f96d0ffb84aadff9f96d0ffb84aadffcf018cff"}, // Mode 6
	{"a7328efa7cd7157569b0aff44aeb481d", "06b8b1ff22ab88ff3e7765ffbea47bff3e7765ff3e7765ff3e7765ff808e70ff808e70ff3e7765ff22ab88ff5b9134ff22ab88ff06b8b1ff3e7765ff808e70ff"}, // Mode 7
	{"f79d843bea1a2bc2941a175ba5c068c6", "ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51ef24dc51"}, // Mode 8
	{"ef1931507a3fb38738f82399bac98baf", "d2deaf38c6bbc73e8fdd3d9f8fdd3d9fbb99dd44cccc11cc8fdd3d9f4eef6c71bb99dd448fdd3d9f8fdd3d9fcccc11cc11ff994411ff99448fdd3d9f8fdd3d9f"}, // Mode 9
	{"dace22a809dff7e5141b6965ae222b83", "2a82a4302882a7253d7a8d972882a725397c9282327e9a5d307f9d52327e9a5d447885ba3b7b908d2a82a4302a82a4303d7a8d972a82a4302c81a23a377c9477"}, // Mode 10
	{"dc8588fbeade12720c43e2c128dddf22", "71c1369556cf2b67a9cf4cf456c12b678ecf41c68ea341c671cf369556a32b6756b22b678ecf41c671a3369571a33695a9a34cf471a336958ecf41c68ecf41c6"}, // Mode 11
	{"8e43250a7875563ae7a34e912c5b2efc", "69627e827388adad5e3a4b53789bc5c37388adad7388adad69627e827388adad69627e8269627e827388adad54141c286e759697789bc5c354141c2854141c28"}, // Mode 12
	{"bf1fedf7a1306495c39381e3173f816c", "87900e06c2554f8ec2554f8ec2554f06c2554f0687900e06c2554f8ec2554f8ec2554f8e87900e06c2554f0687900e0687900e0687900e8e87900e06c2554f8e"}, // Mode 13
	{"4d7e8ab2bb5640e334f3179b265409d2", "a114458fbb054e7fa114458f6b3433b1bb054e7fa114458fbb054e7f85243ca185243ca185243ca185243ca1bb054e7fa114458fbb054e7fbb054e7fa114458f"}, // Mode 14
	{"8595e8062c9e6400dacf53d6b895153a", "b0b0b0927f7f7f137b7b7b0a979797507b7b7b0a8e8e8e39a9a9a980878787279a9a9a598383831c7f7f7f138a8a8a308383831c8a8a8a30b0b0b0927f7f7f13"}, // Mode 15
	{"551cb29f7e415472214f5ed16fa0f73c", "45454582454545821010105c5f5f5f95c8c8c8575f5f5f952a2a2a6f2a2a2a6f939393f4b7b7b78b1010105c1010105cc8c8c857939393f4939393f45f5f5f95"}, // Mode 16
	{"e55ba1d4e858cd61ce46394e194ee6bd", "7070704c4646460e7070702c7070700e4646462c9d9d9d6ac7c7c74c4646460e7070702c9d9d9d6ac7c7c76a4646460e7070702c4646460e4646460ec7c7c72c"}, // Mode 17
	{"c965b0d28ac6b44a90a706d3bca6159b", "ab8168ff9e4365ffa25366ffb5b56bff9a2f64ffa14e66ff992964ffb5b56bffa14e66ffaf9669ffa66867ffa87268ff992964ffab8168ffa97768ffa14e66ff"}, // Mode 18
}

func TestUASTCReferenceModes(t *testing.T) {
	for mode, tc := range uastcReferenceBlocks {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			block, err := hex.DecodeString(tc.block)
			if err != nil {
				t.Fatal(err)
			}
			got, err := DecodeUASTC(4, 4, block)
			if err != nil {
				t.Fatal(err)
			}
			if hex.EncodeToString(got.Pix) != tc.rgba {
				t.Fatalf("got %x, want %s", got.Pix, tc.rgba)
			}
		})
	}
}

func TestUASTCCroppedBlocks(t *testing.T) {
	// Four solid colors, with right and bottom blocks cropped to a single column/row.
	colors := [4][4]byte{{80, 40, 200, 0}, {45, 122, 20, 255}, {96, 2, 214, 99}, {0, 8, 194, 44}}
	var blocks []byte
	for _, c := range colors {
		bits := uint64(0x17)
		for i, v := range c {
			bits |= uint64(v) << (5 + 8*i)
		}
		var b [16]byte
		for i := range 5 {
			b[i] = byte(bits >> (8 * i))
		}
		blocks = append(blocks, b[:]...)
	}
	img, err := DecodeUASTC(5, 5, blocks)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 5 || img.Bounds().Dy() != 5 {
		t.Fatal(img.Bounds())
	}
	for y := range 5 {
		for x := range 5 {
			c := colors[(y/4)*2+x/4]
			i := img.PixOffset(x, y)
			if !bytes.Equal(img.Pix[i:i+4], c[:]) {
				t.Fatalf("at (%d,%d) got %x want %x", x, y, img.Pix[i:i+4], c)
			}
		}
	}
}

func TestUASTCRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name  string
		w, h  int
		block []byte
	}{
		{"zero width", 0, 4, nil}, {"excessive height", 1, 100000001, nil},
		{"short", 4, 4, make([]byte, 15)}, {"long", 4, 4, make([]byte, 17)},
		{"reserved mode", 4, 4, append([]byte{0x45}, make([]byte, 15)...)},
		// Modes 2, 3 and 7 store the partition index immediately after 20 header bits.
		{"reserved two-subset pattern", 4, 4, append([]byte{0x1d, 0, 0xf0, 1}, make([]byte, 12)...)},
		{"reserved three-subset pattern", 4, 4, append([]byte{3, 0, 0xf0, 0}, make([]byte, 12)...)},
		{"reserved mode 7 pattern", 4, 4, append([]byte{7, 0, 0xf0, 1}, make([]byte, 12)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := DecodeUASTC(tc.w, tc.h, tc.block); err == nil {
				t.Fatal("expected invalid input error")
			}
		})
	}
}
