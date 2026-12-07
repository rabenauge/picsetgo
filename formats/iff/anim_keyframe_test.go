package iff

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"testing"
)

func TestANIMInitialWordDelta(t *testing.T) {
	for _, op := range []byte{7, 8} {
		t.Run(fmt.Sprint(op), func(t *testing.T) {
			bmhd := make([]byte, 20)
			binary.BigEndian.PutUint16(bmhd, 16)
			binary.BigEndian.PutUint16(bmhd[2:], 2)
			bmhd[8] = 1
			header := animTestHeader(1, 3)
			header[0] = op
			// One literal in row zero, with row one left at its initial zero.
			delta := animTestDelta([]byte{0, 1, 0x80, 1, 0x80, 1})
			if op == 7 {
				delta = animTestDelta([]byte{1, 0x81})
				binary.BigEndian.PutUint32(delta[32:], uint32(len(delta)))
				delta = append(delta, 0x80, 1)
			}
			initial := animTestForm("ILBM", testChunk{"BMHD", bmhd}, testChunk{"ANHD", header}, testChunk{"DLTA", delta})
			data := animTestFile(initial)
			cfg, err := DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != 16 || cfg.Height != 2 {
				t.Fatalf("DecodeConfig = %+v, %v", cfg, err)
			}
			img, err := (ANIMDecoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if len(img.Frames) != 1 || img.Frames[0].Delay != 5 || img.Meta["animationOperation"] != int(op) {
				t.Fatalf("frames=%v metadata=%v", img.Frames, img.Meta)
			}
			p := img.Image.(*image.Paletted)
			for y := range 2 {
				for x := range 16 {
					want := byte(0)
					if y == 0 && (x == 0 || x == 15) {
						want = 1
					}
					if got := p.ColorIndexAt(x, y); got != want {
						t.Fatalf("(%d,%d)=%d, want %d", x, y, got, want)
					}
				}
			}
			if _, err := (Decoder{}).Decode(initial); err == nil {
				t.Fatal("standalone ILBM accepted a DLTA in lieu of BODY")
			}
		})
	}
}

func TestANIMKeyframesKeepBothReferences(t *testing.T) {
	base := makeILBMForTest(t, 16, 1, 1, 0, nil, []byte{0x80, 0})
	header := animTestHeader(0, 3)
	header[0] = 0
	// The replacement frame supplies its own ByteRun1 BMHD.
	bmhd := make([]byte, 20)
	binary.BigEndian.PutUint16(bmhd, 16)
	binary.BigEndian.PutUint16(bmhd[2:], 1)
	bmhd[8], bmhd[10] = 1, 1
	key := animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"BMHD", bmhd}, testChunk{"BODY", []byte{1, 0x40, 0}})
	unchanged := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(0, 1)}, testChunk{"DLTA", animTestDelta()})
	// With no new BMHD the next replacement uses the current compression.
	packedKey := animTestForm("ILBM", testChunk{"ANHD", header}, testChunk{"BODY", []byte{1, 0x20, 0}})
	changed := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)}, testChunk{"DLTA", animTestDelta([]byte{1, 0x81, 0x10, 0})})
	data := animTestFile(base, key, unchanged, unchanged, packedKey, changed)
	original := bytes.Clone(data)
	img, err := (ANIMDecoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(img.Frames) != 6 || img.Frames[1].Delay != 5 {
		t.Fatalf("frames=%v", img.Frames)
	}
	for i, lit := range []int{0, 1, 0, 1, 2, 3} {
		p := img.Frames[i].Image.(*image.Paletted)
		for x := range 16 {
			if got := p.ColorIndexAt(x, 0) != 0; got != (x == lit) {
				t.Fatalf("frame %d, pixel %d lit=%v, want lit pixel %d", i, x, got, lit)
			}
		}
	}
	if !bytes.Equal(data, original) {
		t.Fatal("keyframe BODY modified in caller's input")
	}
}

func TestANIMKeyframeTransparentColor(t *testing.T) {
	base := makeILBMForTest(t, 16, 1, 1, 0, nil, []byte{0x80, 0})
	bmhd := make([]byte, 20)
	binary.BigEndian.PutUint16(bmhd, 16)
	binary.BigEndian.PutUint16(bmhd[2:], 1)
	bmhd[8], bmhd[9], bmhd[13] = 1, 2, 1
	header := animTestHeader(1, 1)
	header[0] = 0
	key := animTestForm("ILBM", testChunk{"BMHD", bmhd}, testChunk{"ANHD", header}, testChunk{"BODY", []byte{0x80, 0}})
	next := animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, 1)}, testChunk{"DLTA", animTestDelta()})
	img, err := (ANIMDecoder{}).Decode(animTestFile(base, key, next))
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint32{65535, 0, 0} {
		_, _, _, alpha := img.Frames[i].Image.At(0, 0).RGBA()
		if alpha != want {
			t.Fatalf("frame %d alpha=%d, want %d", i, alpha, want)
		}
	}
}
