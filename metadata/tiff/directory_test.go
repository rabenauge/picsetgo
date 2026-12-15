package tiff

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"github.com/rabenauge/picsetgo/metadata"
	"math"
	"testing"
)

// Three main IFDs share a raster and a private field. Leave meaningful bytes
// in the padding and at the end so a rewrite has to preserve them too.
type directoryFixture struct {
	b                []byte
	o                binary.ByteOrder
	big              bool
	count, size, ptr int
}

func directorySample(o binary.ByteOrder, big bool) directoryFixture {
	f := directoryFixture{bytes.Repeat([]byte{0xae}, 897), o, big, 2, 12, 4}
	if o == binary.LittleEndian {
		copy(f.b, "II")
	} else {
		copy(f.b, "MM")
	}
	if big {
		f.count, f.size, f.ptr = 8, 20, 8
		o.PutUint16(f.b[2:], 43)
		o.PutUint16(f.b[4:], 8)
		o.PutUint16(f.b[6:], 0)
	} else {
		o.PutUint16(f.b[2:], 42)
	}
	f.put(f.b[f.ptr:], 128)
	copy(f.b[48:], "Hello TIFF\x00")
	for i := range 3 {
		pos := 128 + 256*i
		if big {
			o.PutUint64(f.b[pos:], 6)
		} else {
			o.PutUint16(f.b[pos:], 6)
		}
		for j, tag := range []uint16{256, 257, 273, 279, 270, 65000} {
			e := f.field(i, j)
			o.PutUint16(e, tag)
			o.PutUint16(e[2:], 4)
			f.put(e[4:], 1)
			v := e[4+f.ptr:]
			switch tag {
			case 256, 257:
				o.PutUint32(v, uint32(i+1))
			case 273:
				o.PutUint32(v, 32)
			case 279:
				o.PutUint32(v, 7)
			case 270:
				o.PutUint16(e[2:], 2)
				f.put(e[4:], 11)
				f.put(v, 48)
			case 65000:
				o.PutUint16(e[2:], 0xd00d)
				f.put(v, 59)
			}
		}
		next := 0
		if i < 2 {
			next = pos + 256
		}
		f.put(f.next(i), uint64(next))
	}
	return f
}
func (f directoryFixture) field(page, field int) []byte {
	p := 128 + page*256 + f.count + field*f.size
	return f.b[p : p+f.size]
}
func (f directoryFixture) next(page int) []byte {
	p := 128 + page*256 + f.count + 6*f.size
	return f.b[p : p+f.ptr]
}
func (f directoryFixture) put(dst []byte, n uint64) {
	if f.big {
		f.o.PutUint64(dst, n)
	} else {
		f.o.PutUint32(dst, uint32(n))
	}
}

func TestDirectoryRewritePreservesReferencedBytes(t *testing.T) {
	for _, o := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, big := range []bool{false, true} {
			f := directorySample(o, big)
			d, err := parseDocument(t.Context(), f.b)
			if err != nil {
				t.Fatal(err)
			}
			if len(d.pages) != 3 || d.pages[1].width != 2 || d.pages[2].height != 3 {
				t.Fatalf("unexpected pages: %+v", d.pages)
			}
			var out bytes.Buffer
			if err := d.rewrite(t.Context(), &out, 1, nil); err != nil || !bytes.Equal(out.Bytes(), f.b) {
				t.Fatalf("no-op copy: %v", err)
			}
			out.Reset()
			newText := []byte("new description\x00")
			if err := d.rewrite(t.Context(), &out, 1, map[uint16]*replacement{270: {2, uint64(len(newText)), newText}, 256: nil}); err != nil {
				t.Fatal(err)
			}
			b := out.Bytes()
			header := 2 * f.ptr
			if !bytes.Equal(b[:f.ptr], f.b[:f.ptr]) || !bytes.Equal(b[header:len(f.b)], f.b[header:]) {
				t.Fatal("original TIFF bytes changed outside first IFD offset")
			}
			got, err := parseDocument(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.pages) != 3 || got.pages[1].width != 0 {
				t.Fatal("wrong page chain or deleted field")
			}
			for i, p := range got.pages {
				if p.height != i+1 {
					t.Fatal("page order changed")
				}
				seen := map[uint16]bool{}
				for _, e := range p.entries {
					seen[e.tag] = true
					switch e.tag {
					case 65000:
						if e.typ != 0xd00d || !bytes.Equal(e.raw, f.field(i, 5)) {
							t.Fatal("private entry changed")
						}
					case 270:
						want := []byte("Hello TIFF\x00")
						if i == 1 {
							want = newText
						}
						if !bytes.Equal(e.data, want) {
							t.Fatalf("description[%d]=%q", i, e.data)
						}
					case 273:
						if o.Uint32(e.data) != 32 {
							t.Fatal("raster moved")
						}
					}
				}
				if !seen[270] || !seen[273] || !seen[65000] {
					t.Fatalf("lost entries: %v", seen)
				}
			}
			if got.pages[0].offset%uint64(f.count) != 0 || got.pages[1].offset%uint64(f.count) != 0 || got.pages[2].offset != 640 {
				t.Fatal("unexpected directory placement")
			}
		}
	}
}

func TestDirectoryRejectsBrokenMainChain(t *testing.T) {
	for _, big := range []bool{false, true} {
		for _, tc := range []struct {
			name   string
			damage func(directoryFixture)
		}{
			{"header pointer", func(f directoryFixture) { f.put(f.b[f.ptr:], 4) }},
			{"cycle", func(f directoryFixture) { f.put(f.next(2), 128) }},
			{"truncated successor", func(f directoryFixture) { f.put(f.next(1), uint64(len(f.b)-2)) }},
			{"out of bounds successor", func(f directoryFixture) { f.put(f.next(1), math.MaxUint64) }},
			{"text in header", func(f directoryFixture) { f.put(f.field(1, 4)[4+f.ptr:], 4) }},
			{"truncated text", func(f directoryFixture) { f.put(f.field(1, 4)[4+f.ptr:], uint64(len(f.b)-3)) }},
			{"overflow count", func(f directoryFixture) {
				f.put(f.field(1, 4)[4:], math.MaxUint64)
				f.o.PutUint16(f.field(1, 4)[2:], 12)
			}},
			{"raster in header", func(f directoryFixture) { f.o.PutUint32(f.field(2, 2)[4+f.ptr:], 4) }},
			{"truncated raster", func(f directoryFixture) { f.o.PutUint32(f.field(2, 2)[4+f.ptr:], uint32(len(f.b)-1)) }},
			{"strip array mismatch", func(f directoryFixture) { f.put(f.field(2, 3)[4:], 0) }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				f := directorySample(binary.BigEndian, big)
				tc.damage(f)
				if _, err := parseDocument(t.Context(), f.b); err == nil {
					t.Fatal("accepted malformed TIFF")
				}
			})
		}
	}
}

func TestDirectorySparseTilesAndCancellation(t *testing.T) {
	f := directorySample(binary.LittleEndian, true)
	for i, tag := range []uint16{324, 325} {
		e := f.field(2, 2+i)
		f.o.PutUint16(e, tag)
		f.o.PutUint32(e[4+f.ptr:], 0)
	}
	d, err := parseDocument(t.Context(), f.b)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := parseDocument(ctx, f.b); !errors.Is(err, context.Canceled) {
		t.Fatalf("parse error = %v", err)
	}
	var dst bytes.Buffer
	if err := d.rewrite(ctx, &dst, 2, nil); !errors.Is(err, context.Canceled) || dst.Len() != 0 {
		t.Fatalf("canceled rewrite: %d bytes, %v", dst.Len(), err)
	}
}

func TestDirectoryValidatesLegacySingleRawStrip(t *testing.T) {
	f := directorySample(binary.LittleEndian, false)
	// A 3x2 grayscale image whose only strip ends exactly at EOF.
	for i, v := range []struct {
		tag   uint16
		value uint32
	}{{256, 3}, {257, 2}, {258, 8}, {259, 1}, {273, uint32(len(f.b) - 6)}, {277, 1}} {
		e := f.field(1, i)
		f.o.PutUint16(e, v.tag)
		f.o.PutUint16(e[2:], 4)
		f.put(e[4:], 1)
		f.o.PutUint32(e[8:], v.value)
	}
	d, err := parseDocument(t.Context(), f.b)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := d.rewrite(t.Context(), &out, 1, map[uint16]*replacement{315: {2, 2, []byte{'X', 0}}}); err != nil {
		t.Fatal(err)
	}
	rewritten, err := parseDocument(t.Context(), out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rewritten.pages[1].entries {
		if e.tag == 279 {
			t.Fatal("rewriter synthesized strip byte count")
		}
	}
	f.o.PutUint32(f.field(1, 4)[8:], uint32(len(f.b)-5))
	if _, err := parseDocument(t.Context(), f.b); err == nil {
		t.Fatal("accepted truncated legacy strip")
	}
}

func TestDirectoryRetainsSubIFDAndMakerNote(t *testing.T) {
	f := directorySample(binary.BigEndian, true)
	// Store a SubIFD inside the original address space. Its only entry is an
	// opaque MakerNote with an embedded absolute offset and vendor bytes.
	const child = 784
	f.o.PutUint64(f.b[child:], 1)
	maker := f.b[child+8:]
	f.o.PutUint16(maker, 37500)
	f.o.PutUint16(maker[2:], 7)
	f.put(maker[4:], 16)
	f.put(maker[12:], 864)
	f.put(maker[20:], 0)
	f.put(f.b[864:], 32)
	copy(f.b[872:], "vendor01")
	e := f.field(1, 5)
	f.o.PutUint16(e, 330)
	f.o.PutUint16(e[2:], 18)
	f.put(e[12:], child)
	d, err := parseDocument(t.Context(), f.b)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := d.rewrite(t.Context(), &out, 1, map[uint16]*replacement{270: {2, 2, []byte{'X', 0}}}); err != nil {
		t.Fatal(err)
	}
	rewritten, err := parseDocument(t.Context(), out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(rewritten.pages) != 3 {
		t.Fatal("SubIFD counted as a page")
	}
	var found bool
	for _, v := range rewritten.pages[1].entries {
		if v.tag == 330 {
			found = bytes.Equal(v.raw, e)
		}
	}
	if !found || !bytes.Equal(out.Bytes()[child:880], f.b[child:880]) {
		t.Fatal("SubIFD pointer or MakerNote bytes changed")
	}
	f.put(e[12:], uint64(len(f.b)-8))
	if _, err := parseDocument(t.Context(), f.b); err == nil {
		t.Fatal("accepted truncated SubIFD table")
	}
}

func TestDirectoryDeclaredIFDsBeforeData(t *testing.T) {
	for _, big := range []bool{false, true} {
		f := directorySample(binary.LittleEndian, big)
		// The ghost area follows the header, before the first IFD and all pixels.
		for i := range 3 {
			f.o.PutUint32(f.field(i, 2)[4+f.ptr:], 840)
			f.put(f.field(i, 4)[4+f.ptr:], 856)
		}
		copy(f.b[856:], "Hello TIFF\x00")
		ghost := f.b[2*f.ptr : 128]
		copy(ghost, "GDAL_STRUCTURAL_METADATA_SIZE=000024 bytes\nLAYOUT=IFDS_BEFORE_DATA\n")
		d, err := parseDocument(t.Context(), f.b)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := d.rewrite(t.Context(), &out, 0, nil); err != nil || !bytes.Equal(out.Bytes(), f.b) {
			t.Fatal("no-op on COG", err)
		}
		patch := map[uint16]*replacement{315: {2, 2, []byte{'X', 0}}}
		out.Reset()
		if err := d.rewrite(t.Context(), &out, 0, patch); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
			t.Fatal("changed IFD-before-data layout", err)
		}
		copy(ghost, "GDAL_STRUCTURAL_METADATA_SIZE=000000 bytes\n")
		// Identical bytes outside the declared area carry no layout restriction.
		if err := d.rewrite(t.Context(), &out, 0, patch); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFloatingPointSampleFormat(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		d := document{order: order}
		tech := &metadata.TechnicalMetadata{}
		tech.SetChannelDepths(16, 16)
		b := make([]byte, 4)
		order.PutUint16(b, 3)
		order.PutUint16(b[2:], 3)
		page := directory{entries: []entry{{tag: 339, typ: 3, count: 2, data: b}}}
		if h := d.samples(&page, tech); h == nil || h.SampleType != metadata.SampleHalfFloat || h.IsHDR != nil {
			t.Fatal(h)
		}
		order.PutUint16(b, 1)
		if h := d.samples(&page, tech); h == nil || h.SampleType != metadata.SampleMixed {
			t.Fatal(h)
		}
	}
}
