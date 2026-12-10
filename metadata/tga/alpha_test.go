package tga

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestNewTGAAttributesType(t *testing.T) {
	for _, tc := range []struct {
		name                                      string
		kind, depth, paletteDepth, declared, want byte
		payload                                   []byte
		ambiguous                                 bool
	}{
		{"declared RGBA", 2, 32, 0, 8, 3, []byte{0, 0, 0, 12, 0, 0, 0, 77}, false},
		{"declared gray alpha", 3, 16, 0, 8, 3, []byte{10, 22, 10, 19}, false},
		{"declared 15-bit", 2, 15, 0, 1, 3, []byte{0, 0, 0, 0}, false},
		{"declared 16-bit", 2, 16, 0, 1, 3, []byte{0, 0, 0, 0}, false},
		{"24-bit RGB", 2, 24, 0, 0, 0, []byte{1, 2, 3, 4, 5, 6}, false},
		{"uninterpreted count", 2, 32, 0, 7, 2, []byte{0, 0, 0, 12, 0, 0, 0, 77}, false},
		{"undeclared 16-bit", 2, 16, 0, 0, 0, []byte{0, 0, 0, 128}, false},
		{"undeclared opaque gray", 3, 16, 0, 0, 0, []byte{10, 255, 15, 255}, false},
		{"undeclared gray", 3, 16, 0, 0, 0, []byte{10, 255, 15, 0}, true},
		{"undeclared RGBA", 2, 32, 0, 0, 0, []byte{0, 0, 0, 255, 0, 0, 0, 250}, true},
		{"opaque repeat", 10, 32, 0, 0, 0, []byte{0x81, 1, 2, 3, 255}, false},
		{"ambiguous repeat", 11, 16, 0, 0, 0, []byte{0x81, 3, 21}, true},
		{"ambiguous literal in RLE", 11, 16, 0, 0, 0, []byte{1, 15, 255, 3, 12}, true},
		{"mixed opaque RLE", 11, 16, 0, 0, 0, []byte{0x80, 15, 255, 0, 3, 255}, false},
		{"declared 32-bit palette", 1, 8, 32, 8, 3, []byte{1, 2, 3, 0, 4, 5, 6, 9, 0, 1}, false},
		{"declared 16-bit palette", 1, 8, 16, 1, 3, []byte{1, 2, 3, 4, 0, 1}, false},
		{"declared 15-bit palette", 1, 8, 15, 1, 3, []byte{1, 2, 3, 4, 0, 1}, false},
		{"undeclared opaque palette", 9, 8, 32, 0, 0, []byte{1, 2, 3, 255, 4, 5, 6, 255, 0x81, 0}, false},
		{"unused nonopaque palette entry", 9, 8, 32, 0, 0, []byte{1, 2, 3, 255, 4, 5, 6, 0, 0x81, 0}, true},
		{"unrelated palette on RGB", 2, 24, 32, 0, 0, []byte{1, 2, 3, 0, 4, 5, 6, 0, 1, 2, 3, 4, 5, 6}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := containerImage(tc.kind, tc.depth, tc.payload)
			b[17] = tc.declared
			if tc.paletteDepth != 0 {
				b[1], b[5], b[7] = 1, 2, tc.paletteDepth
			}
			b = append(b, 1, 2, 3, 4) // Trailing application data is never sampled.
			d, err := parseDocument(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			got, err := d.newAttributesType(t.Context())
			if tc.ambiguous {
				if !errors.Is(err, metadata.ErrUnsupported) {
					t.Fatalf("ambiguous alpha: error %v", err)
				}
			} else if err != nil || got != tc.want {
				t.Fatalf("attributes type %d, %v, want %d", got, err, tc.want)
			}
		})
	}
}

func TestNewTGAAttributesTypeExaminesLastRawSample(t *testing.T) {
	pixels := bytes.Repeat([]byte{7, 255}, 32769)
	pixels[len(pixels)-1] = 128
	b := containerImage(3, 16, pixels)
	binary.LittleEndian.PutUint16(b[12:], 32769)
	d, err := parseDocument(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.newAttributesType(t.Context()); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("missed undeclared alpha on final pixel: %v", err)
	}
}

func TestNewTGAAttributesTypeCancellation(t *testing.T) {
	d, err := parseDocument(t.Context(), containerImage(3, 16, []byte{1, 255, 2, 255}))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := d.newAttributesType(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
