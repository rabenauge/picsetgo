package tiff

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestDocumentNamesAndReducedPages(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		for _, big := range []bool{false, true} {
			f := directorySample(order, big)
			// The first two directories share an out-of-line name. The last is unnamed.
			for i := range 2 {
				order.PutUint16(f.field(i, 4), 285)
			}
			reduced := f.field(0, 5)
			order.PutUint16(reduced, 254)
			order.PutUint16(reduced[2:], 4)
			order.PutUint32(reduced[4+f.ptr:], 1)
			a := Adapter{Page: 2, NewFieldStandard: "TIFF"}
			var data bytes.Buffer
			patch := metadata.Patch{
				{Op: metadata.Set, Field: metadata.XResolution, Values: []string{"100"}},
				{Op: metadata.Set, Field: metadata.YResolution, Values: []string{"200"}},
				{Op: metadata.Set, Field: metadata.ResolutionUnit, Values: []string{"3"}},
			}
			if err := a.Rewrite(t.Context(), bytes.NewReader(f.b), &data, patch); err != nil {
				t.Fatal(err)
			}
			m, err := a.Read(t.Context(), &data)
			if err != nil {
				t.Fatal(err)
			}
			d := m.Document
			if d == nil || d.Width != 3 || d.Height != 3 || d.XResolution != 254 || d.YResolution != 508 || !slices.Equal(d.PageNames, []string{"Hello TIFF", "Hello TIFF", ""}) || d.HasThumbnail == nil || !*d.HasThumbnail || len(m.Previews) != 1 {
				t.Fatal(d, m.Previews)
			}
			p := m.Previews[0]
			if p.Type != metadata.PreviewThumbnail || p.Width != 1 || p.Height != 1 || p.Format != "tiff" || p.Valid != nil || p.Offset != nil {
				t.Fatal(p)
			}
		}
	}
}

func TestReducedJPEGSubIFD(t *testing.T) {
	for _, big := range []bool{false, true} {
		f := directorySample(binary.LittleEndian, big)
		// Move the last directory out of the main chain and reference it twice.
		f.put(f.next(1), 0)
		e := f.field(0, 5)
		f.o.PutUint16(e, 330)
		f.o.PutUint16(e[2:], 13)
		f.put(e[4:], 2)
		offsets := e[4+f.ptr:]
		if !big {
			f.put(offsets, 80)
			offsets = f.b[80:]
		}
		f.o.PutUint32(offsets, 640)
		f.o.PutUint32(offsets[4:], 640)
		f.o.PutUint16(f.field(2, 2), 513)
		f.o.PutUint16(f.field(2, 3), 514)
		e = f.field(2, 5)
		f.o.PutUint16(e, 255)
		f.o.PutUint16(e[2:], 3)
		f.o.PutUint16(e[4+f.ptr:], 2)
		for index := range 2 {
			m, err := (Adapter{Page: index}).Read(t.Context(), bytes.NewReader(f.b))
			if err != nil {
				t.Fatal(err)
			}
			if m.PageCount != 2 || len(m.Previews) != 1-index || m.Document == nil || m.Document.HasThumbnail == nil || *m.Document.HasThumbnail != (index == 0) {
				t.Fatal(m.Document, m.Previews)
			}
			if index == 0 {
				p := m.Previews[0]
				if p.Offset == nil || *p.Offset != 32 || p.Size != 7 || p.Format != "jpeg" || p.Valid != nil || p.Width != 3 || p.Height != 3 {
					t.Fatal(p)
				}
			}
		}
	}
}

func TestIgnoreDamagedSubIFDAndMask(t *testing.T) {
	f := directorySample(binary.LittleEndian, false)
	f.put(f.next(1), 0)
	e := f.field(0, 5)
	f.o.PutUint16(e, 330)
	f.o.PutUint16(e[2:], 4)
	f.put(e[4+f.ptr:], 640)
	// This child has a complete table but an out-of-bounds strip.
	f.put(f.field(2, 2)[4+f.ptr:], 999)
	e = f.field(1, 5)
	f.o.PutUint16(e, 254)
	f.o.PutUint16(e[2:], 4)
	f.put(e[4+f.ptr:], 5)
	m, err := (Adapter{}).Read(t.Context(), bytes.NewReader(f.b))
	if err != nil || m.PageCount != 2 || len(m.Warnings) != 1 || len(m.Previews) != 0 {
		t.Fatal(m, err)
	}
}
