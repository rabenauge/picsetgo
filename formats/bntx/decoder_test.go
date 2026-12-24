package bntx_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"image/color"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo/formats/bntx"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata/decoded"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func TestPitchAndChannels(t *testing.T) {
	for _, tc := range []struct {
		id, channels uint32
		want         color.NRGBA
	}{
		{0x0201, 0x01020202, color.NRGBA{10, 10, 10, 255}},
		{0x0901, 0x01000203, color.NRGBA{20, 10, 0, 255}},
		{0x0b06, 0x05020304, color.NRGBA{30, 20, 10, 40}},
		{0x0c01, 0x05040302, color.NRGBA{30, 20, 10, 40}},
		{0x0b01, 0, color.NRGBA{}},
	} {
		b := testfixture.BNTX()
		le := binary.LittleEndian
		le.PutUint16(b[0x112:], 1)
		for off, v := range map[int]uint32{0x11c: tc.id, 0x124: 2, 0x128: 2, 0x158: tc.channels} {
			le.PutUint32(b[off:], v)
		}
		copy(b[0x420:], []byte{10, 20, 30, 40})
		img, err := bntx.Decode(bytes.NewBuffer(b))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 1); got != tc.want {
			t.Errorf("%#x swizzle %#x got %v want %v", tc.id, tc.channels, got, tc.want)
		}
	}
}

func TestASTCFootprints(t *testing.T) {
	for i, wh := range [][2]int{{4, 4}, {5, 4}, {5, 5}, {6, 5}, {6, 6}, {8, 5}, {8, 6}, {8, 8}, {10, 5}, {10, 6}, {10, 8}, {10, 10}, {12, 10}, {12, 12}} {
		b := testfixture.BNTX()
		for off, v := range map[int]int{0x21c: 0x2d01 + i*256, 0x224: wh[0], 0x228: wh[1]} {
			binary.LittleEndian.PutUint32(b[off:], uint32(v))
		}
		img, err := bntx.DecodeLayer(bytes.NewReader(b), 1, 1, 0)
		if err != nil {
			t.Fatal(err)
		}
		if img.At(wh[0]-1, wh[1]-1) != (color.NRGBA{60, 0, 0, 255}) {
			t.Errorf("ASTC %v edge", wh)
		}
	}
}

func TestHeaderAndSelection(t *testing.T) {
	b := testfixture.BNTX()
	cfg, err := bntx.DecodeConfig(bytes.NewReader(b[:0x400]))
	if err != nil || cfg.Width != 35 || cfg.Height != 33 {
		t.Fatal(cfg, err)
	}
	for _, args := range [][3]int{{-1, 0, 0}, {2, 0, 0}, {1, 2, 0}, {1, 1, -1}, {1, 1, 2}} {
		if _, err := bntx.DecodeLayer(bytes.NewReader(b), args[0], args[1], args[2]); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	a := texture.BNTXAdapter{Index: 1}
	m, err := a.Read(t.Context(), bytes.NewBuffer(b[:0x400]))
	if err != nil {
		t.Fatal(err)
	}
	img, err := bntx.DecodeTexture(bytes.NewReader(b), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	view, err := decoded.FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if view.Width != 3 || m.Width != 6 || !reflect.DeepEqual(view.Texture, m.Texture) {
		t.Fatalf("decoded %+v, native %+v", view.Texture, m.Texture)
	}
	binary.LittleEndian.PutUint32(b[0x21c:], 0xdead)
	m, err = a.Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Texture.TextureFormat != "0xdead" || len(m.Warnings) == 0 {
		t.Fatal(m, err)
	}
	if _, err := bntx.DecodeTexture(bytes.NewReader(b), 1, 0); err == nil {
		t.Fatal("decoded unknown format")
	}
}

func TestCubeFaces(t *testing.T) {
	b := testfixture.BNTX()
	for off, v := range map[int]uint32{0x124: 4, 0x128: 4, 0x130: 6, 0x134: 0, 0x150: 6 * 512, 0x15c: 3} {
		binary.LittleEndian.PutUint32(b[off:], v)
	}
	clear(b[0xe00:0xe08])
	binary.LittleEndian.PutUint16(b[0xe00:], 0x7e0)
	v, err := bntx.DecodeLayer(bytes.NewReader(b), 0, 5, 0)
	if err != nil || v.At(3, 3) != (color.NRGBA{0, 255, 0, 255}) || v.Meta["faceCount"] != 6 {
		t.Fatal(v, err)
	}
	binary.LittleEndian.PutUint32(b[0x130:], 3)
	if _, err := bntx.Decode(bytes.NewReader(b)); err == nil {
		t.Fatal("accepted incomplete cubemap")
	}
}

func TestTruncatedAndOverlapping(t *testing.T) {
	b := testfixture.BNTX()
	if _, err := bntx.Decode(bytes.NewReader(b[:0xa07])); err == nil {
		t.Fatal("missing last block byte")
	}
	for _, off := range []int{0x110, 0x190, 0x298} {
		b = testfixture.BNTX()
		switch off {
		case 0x110:
			b[0x111] = 3
		case 0x190:
			binary.LittleEndian.PutUint64(b[off:], 0x100)
		case 0x298:
			binary.LittleEndian.PutUint64(b[off:], 0xc00)
		}
		if _, err := bntx.DecodeTexture(bytes.NewReader(b), off/256-1, 0); err == nil {
			t.Errorf("accepted invalid field at %#x", off)
		}
	}
}

// Use the same BC5 and BC7 reference blocks as the DDS tests.
func TestBCFormats(t *testing.T) {
	for _, tc := range []struct {
		id    uint32
		block string
		pixel color.NRGBA
	}{
		{0x1b06, "0a0000000000000000f8000000000000", color.NRGBA{255, 0, 0, 170}},
		{0x1c01, "400000000000000000f8000000000000", color.NRGBA{255, 0, 0, 64}},
		{0x1d01, "d250080000000000", color.NRGBA{210, 0, 0, 255}},
		{0x1d02, "7f00000000000000", color.NRGBA{255, 0, 0, 255}},
		{0x1e01, "d2500800000000002d0d080000000000", color.NRGBA{210, 45, 0, 255}},
		{0x1e02, "81000000000000007f00000000000000", color.NRGBA{0, 255, 0, 255}},
		{0x2006, "40833e917513007f1132547698badcfe", color.NRGBA{12, 18, 220, 0}},
	} {
		b := testfixture.BNTX()
		le := binary.LittleEndian
		le.PutUint32(b[0x11c:], tc.id)
		le.PutUint32(b[0x124:], 4)
		le.PutUint32(b[0x128:], 4)
		block, err := hex.DecodeString(tc.block)
		if err != nil {
			t.Fatal(err)
		}
		copy(b[0x400:], block)
		img, err := bntx.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.At(0, 0); got != tc.pixel {
			t.Errorf("%#x got %v want %v", tc.id, got, tc.pixel)
		}
	}
}

func TestBlockLinearMipHeight(t *testing.T) {
	b := testfixture.BNTX()
	le := binary.LittleEndian
	le.PutUint16(b[0x116:], 2)
	le.PutUint32(b[0x124:], 72)
	le.PutUint32(b[0x128:], 40)
	le.PutUint32(b[0x150:], 0xe00)
	le.PutUint64(b[0x198:], 0xe00)
	// Mip 1 has 9 by 5 BC1 blocks. Its second GOB column starts 512
	// bytes after the first, half the column stride at the base level.
	clear(b[0x1000:0x1008])
	le.PutUint16(b[0x1000:], 0x001f)
	img, err := bntx.DecodeTexture(bytes.NewReader(b), 0, 1)
	if err != nil || img.At(35, 0) != (color.NRGBA{0, 0, 255, 255}) {
		t.Fatal(img, err)
	}
}
