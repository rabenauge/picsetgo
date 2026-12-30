package ico_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/ico"
)

func directory(t *testing.T, cursor bool) []byte {
	t.Helper()
	buf := bytes.Buffer{}
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 6+2*16)
	b[2], b[4] = 1, 2
	if cursor {
		b[2] = 2
	}
	le := binary.LittleEndian
	d := b[6:]
	d[0], d[1], d[8], d[12] = 2, 1, 40, 38
	d = d[16:]
	d[0], d[1], d[4], d[6], d[12] = 4, 3, 2, 1, 78
	le.PutUint32(d[8:], uint32(buf.Len()))
	dib := make([]byte, 40)
	dib[0], dib[4], dib[8], dib[12], dib[14] = 40, 2, 2, 1, 24
	return append(append(b, dib...), buf.Bytes()...)
}

func TestSelectionAndHotspot(t *testing.T) {
	for _, cursor := range []bool{false, true} {
		a := ico.Adapter{Cursor: cursor}
		b := directory(t, cursor)
		m, err := a.Read(t.Context(), bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if m.Width != 4 || m.Height != 3 || m.PageCount != 2 || *m.PageIndex != 1 || m.Technical.ColorModel != "RGBA" || len(m.Previews) != 2 {
			t.Fatal(m, m.Technical)
		}
		if cursor && (m.Retro == nil || m.Retro.Hotspot == nil || *m.Retro.Hotspot != (metadata.FrameOffset{X: 2, Y: 1})) {
			t.Fatal(m.Retro)
		}
		for i, p := range m.Previews {
			if p.Valid != nil || p.Type != metadata.PreviewIcon || p.Offset == nil || *p.Offset != int64(38+40*i) || p.Size <= 0 || p.Format != []string{"dib", "png"}[i] {
				t.Fatal(p)
			}
		}
		var r metadata.Registry
		if err := r.Register(a); err != nil {
			t.Fatal(err)
		}
		entry, err := r.ForEntry(m.Format, 0)
		if err != nil {
			t.Fatal(err)
		}
		m, err = entry.Read(t.Context(), m.Format, bytes.NewReader(b))
		if err != nil || m.Width != 2 || m.Height != 1 || m.Technical.BitsPerPixel != 24 || m.Technical.AlphaMode != "AND mask" {
			t.Fatal(m, err)
		}
		b[6+16+12] = 0
		m, err = a.Read(t.Context(), bytes.NewReader(b))
		if err != nil || *m.PageIndex != 0 || len(m.Warnings) == 0 {
			t.Fatal(m, err)
		}
		a.Entry = new(1)
		if _, err := a.Read(t.Context(), bytes.NewReader(b)); err == nil {
			t.Fatal("damaged selected entry fell back")
		}
	}
}
