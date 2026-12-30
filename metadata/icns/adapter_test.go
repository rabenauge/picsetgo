package icns_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/icns"
)

func TestRankedPreviews(t *testing.T) {
	b := []byte("icns\x00\x00\x00\x00")
	add := func(kind string, data []byte) {
		b = append(b, kind...)
		b = binary.BigEndian.AppendUint32(b, uint32(len(data)+8))
		b = append(b, data...)
	}
	add("ics4", make([]byte, 128))
	add("s8mk", make([]byte, 256))
	add("ic05", []byte("ARGB"))
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewGray16(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	add("icp6", pngData.Bytes())
	binary.BigEndian.PutUint32(b[4:], uint32(len(b)))
	for i, kind := range []string{"icp6", "ic05", "ics4"} {
		m, err := (icns.Adapter{Entry: i}).Read(t.Context(), bytes.NewReader(b))
		if err != nil || m.PageCount != 3 || *m.PageIndex != i || m.Variant != kind || len(m.Previews) != 3 || m.Technical.BitsPerPixel != []int{16, 32, 4}[i] || *m.Technical.HasAlpha != (i > 0) {
			t.Fatal(i, m, err)
		}
		p := m.Previews[i]
		if p.Type != metadata.PreviewIcon || p.Valid != nil || p.Offset == nil || p.Size <= 0 || string(b[*p.Offset-8:*p.Offset-4]) != kind {
			t.Fatal(p)
		}
	}
	if _, err := (icns.Adapter{Entry: 3}).Read(t.Context(), bytes.NewReader(b)); err == nil {
		t.Fatal("mask listed as icon")
	}
	if _, err := (icns.Adapter{}).Read(t.Context(), bytes.NewReader(b[:len(b)-1])); err == nil {
		t.Fatal("truncated file")
	}
}
