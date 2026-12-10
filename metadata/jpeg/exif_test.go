package jpeg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestEXIFPreservesOffsets(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		t.Run(order.String(), func(t *testing.T) {
			tiff := make([]byte, 80)
			copy(tiff, "MM")
			if order == binary.LittleEndian {
				copy(tiff, "II")
			}
			order.PutUint16(tiff[2:], 42)
			order.PutUint32(tiff[4:], 8)
			order.PutUint16(tiff[8:], 2)
			order.PutUint16(tiff[10:], 0x13b)
			order.PutUint16(tiff[12:], 2)
			order.PutUint32(tiff[14:], 3)
			copy(tiff[18:], "Al")
			// A private tag points to the same MakerNote bytes after an edit.
			order.PutUint16(tiff[22:], 0xc800)
			order.PutUint16(tiff[24:], 7)
			order.PutUint32(tiff[26:], 8)
			order.PutUint32(tiff[30:], 64)
			order.PutUint32(tiff[34:], 42) // thumbnail IFD
			copy(tiff[64:], "Vendor\x00!")
			input := append([]byte("Exif\x00\x00"), tiff...)
			p := metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"An author outside the IFD"}}}
			out, err := rewriteEXIF(input, p)
			if err != nil {
				t.Fatal(err)
			}
			fields, err := parseEXIF(out)
			if err != nil || !slices.Equal(fields[metadata.Authors], p[0].Values) {
				t.Fatalf("read got %v, %v", fields, err)
			}
			newTIFF := out[6:]
			if !bytes.Equal(newTIFF[8:len(tiff)], tiff[8:]) {
				t.Fatal("original TIFF body or private value moved")
			}
			ifd := newTIFF[order.Uint32(newTIFF[4:]):]
			if !bytes.Equal(ifd[14:26], tiff[22:34]) || order.Uint32(ifd[26:]) != 42 {
				t.Fatal("private entry or thumbnail pointer changed")
			}
			again, err := rewriteEXIF(out, p)
			if err != nil || !bytes.Equal(again, out) {
				t.Fatal("identical repeated patch changed EXIF", err)
			}
			out, err = rewriteEXIF(out, metadata.Patch{{Op: metadata.Remove, Field: metadata.Authors}})
			if err != nil {
				t.Fatal(err)
			}
			fields, err = parseEXIF(out)
			if err != nil || len(fields) != 0 {
				t.Fatal(fields, err)
			}
		})
	}
}

func TestEXIFRejectsUnsafeInput(t *testing.T) {
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Description, Values: []string{"x"}}}
	src, err := rewriteEXIF(nil, p)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(src); i++ {
		if _, err := parseEXIF(src[:i]); err == nil {
			t.Fatalf("accepted truncation at %d", i)
		}
	}
	p[0].Values = []string{"naïve"}
	if _, err := rewriteEXIF(src, p); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestEXIFLimitIncludesAPP1Identifier(t *testing.T) {
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Description, Values: []string{string(bytes.Repeat([]byte{'a'}, 65503))}}}
	if _, err := rewriteEXIF(nil, p); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("oversized APP1 payload: %v", err)
	}
}
