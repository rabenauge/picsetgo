package tga

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"
)

func containerImage(kind, depth byte, payload []byte) []byte {
	// Two pixels with an opaque image ID.
	b := make([]byte, 18)
	b[0], b[2], b[12], b[14], b[16] = 3, kind, 2, 1, depth
	b = append(b, 255, 0, 7)
	return append(b, payload...)
}

func TestParseTGAImages(t *testing.T) {
	for _, tc := range []struct {
		name                                      string
		kind, depth, paletteEntries, paletteDepth byte
		payload                                   []byte
	}{
		{"indexed", 1, 8, 2, 15, []byte{0, 0, 0, 0, 0, 1}},
		{"wide indices", 1, 16, 2, 24, []byte{1, 2, 3, 4, 5, 6, 0, 1, 1, 1}},
		{"repeat indices", 9, 8, 1, 32, []byte{1, 2, 3, 4, 0x81, 0}},
		{"raw wide indices", 9, 16, 1, 16, []byte{1, 2, 1, 0, 1, 0, 1}},
		{"truecolor", 2, 15, 0, 0, []byte{1, 2, 3, 4}},
		{"truecolor with extra palette", 2, 24, 1, 16, []byte{1, 2, 1, 2, 3, 4, 5, 6}},
		{"repeat truecolor", 10, 32, 0, 0, []byte{0x81, 1, 2, 3, 4}},
		{"gray", 3, 16, 0, 0, []byte{1, 2, 3, 4}},
		{"raw gray packet", 11, 8, 0, 0, []byte{1, 7, 42}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := containerImage(tc.kind, tc.depth, tc.payload)
			if tc.paletteEntries > 0 {
				b[1], b[5], b[7] = 1, tc.paletteEntries, tc.paletteDepth
				if tc.depth == 16 && (tc.kind == 1 || tc.kind == 9) {
					b[4] = 1 // First index 256.
				}
			}
			b = append(b, "uninterpreted trailer"...)
			d, err := parseDocument(context.Background(), b)
			if err != nil {
				t.Fatal(err)
			}
			if d.width != 2 || d.height != 1 || !bytes.Equal(d.id, []byte{255, 0, 7}) || d.hasFooter || d.extension != nil || !bytes.Equal(d.data, b) {
				t.Fatalf("incorrect legacy document: %+v", d)
			}
		})
	}
}

func TestTGACrossRowRun(t *testing.T) {
	for _, tc := range []struct {
		name    string
		packets []byte
		cross   bool
	}{
		{"two full row repeats", []byte{0x82, 9, 0x82, 8}, false},
		{"repeat begins partway through row", []byte{1, 7, 8, 0x81, 9, 1, 4, 5}, true},
		{"one repeat spans two rows", []byte{0x85, 9}, true},
		{"raw packet spans two rows", []byte{5, 1, 2, 3, 4, 5, 6}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := containerImage(11, 8, tc.packets)
			b[12], b[14] = 3, 2
			d, err := parseDocument(t.Context(), b)
			if err != nil {
				t.Fatal(err)
			}
			if d.crossRowRun != tc.cross {
				t.Fatalf("crossRowRun = %v, want %v", d.crossRowRun, tc.cross)
			}
		})
	}
}

func TestInvalidTGAImageExtent(t *testing.T) {
	gray := func() []byte { return containerImage(3, 8, []byte{0, 1}) }
	set := func(i int, x byte) []byte {
		b := gray()
		b[i] = x
		return b
	}
	indexed := func(first, count uint16, depth byte) []byte {
		b := containerImage(1, 8, []byte{0, 1, 2, 0, 0})
		b[1], b[7] = 1, depth
		binary.LittleEndian.PutUint16(b[3:], first)
		binary.LittleEndian.PutUint16(b[5:], count)
		return b
	}
	for name, b := range map[string][]byte{
		"incomplete header":               gray()[:17],
		"empty width":                     set(12, 0),
		"unknown type":                    set(2, 129),
		"unknown map type":                set(1, 2),
		"indexed without map":             set(2, 1),
		"palette range above index depth": indexed(255, 2, 15),
		"palette range exceeds 16 bits":   indexed(65535, 2, 15),
		"empty palette":                   indexed(0, 0, 16),
		"bad palette depth":               indexed(0, 1, 7),
		"short palette":                   indexed(0, 2, 32),
		"gray depth":                      set(16, 24),
		"reserved interleave":             set(17, 0xc0),
		"truncated ID":                    set(0, 9),
		"short raw":                       gray()[:22],
		"missing packet":                  containerImage(10, 24, nil),
		"short repeat":                    containerImage(10, 24, []byte{0x81, 7, 8}),
		"short raw packet":                containerImage(11, 8, []byte{1, 7}),
		"packet overruns pixels":          containerImage(11, 8, []byte{0x82, 7}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseDocument(context.Background(), b); err == nil {
				t.Fatal("accepted invalid image")
			}
		})
	}
}

func containerFooter(b []byte, ext, dir uint32) []byte {
	f := make([]byte, 26)
	binary.LittleEndian.PutUint32(f, ext)
	binary.LittleEndian.PutUint32(f[4:], dir)
	copy(f[8:], "TRUEVISION-XFILE.\x00")
	return append(b, f...)
}

// The extension follows the scan-line and postage-stamp areas and precedes
// the correction table, a developer field, and the developer directory.
func containerWithAreas() []byte {
	b := containerImage(3, 8, []byte{99, 42})
	b = binary.LittleEndian.AppendUint32(b, 21) // Scan line at 23.
	b = append(b, 2, 1, 99, 42)                 // Stamp at 27.
	ext := make([]byte, 495)
	binary.LittleEndian.PutUint16(ext, 495)
	binary.LittleEndian.PutUint32(ext[482:], 526)
	binary.LittleEndian.PutUint32(ext[486:], 27)
	binary.LittleEndian.PutUint32(ext[490:], 23)
	b = append(b, ext...) // Offset 31.
	b = append(b, make([]byte, 2048)...)
	b = append(b, "tag"...)
	dir := []byte{1, 0, 99, 0, 0, 0, 0, 0, 3, 0, 0, 0}
	binary.LittleEndian.PutUint32(dir[4:], 2574)
	b = append(b, dir...) // Offset 2577.
	return containerFooter(b, 31, 2577)
}

func TestTGAExtensionRanges(t *testing.T) {
	b := containerWithAreas()
	d, err := parseDocument(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	if !d.hasFooter || d.extOffset != 31 || !bytes.Equal(d.extension, b[31:526]) {
		t.Fatal("lost extension area")
	}
	edit := func(i int, n uint32) func([]byte) { return func(b []byte) { binary.LittleEndian.PutUint32(b[i:], n) } }
	for name, corrupt := range map[string]func([]byte){
		"bad signature terminator":             func(b []byte) { b[len(b)-1] = '!' },
		"extension points to footer":           edit(2589, 2589),
		"extension points into pixels":         edit(2589, 21),
		"extension size excludes size field":   func(b []byte) { binary.LittleEndian.PutUint16(b[31:], 1) },
		"extension size exceeds file":          func(b []byte) { binary.LittleEndian.PutUint16(b[31:], 65535) },
		"correction table truncated":           edit(31+482, 1500),
		"correction table overlaps extension":  edit(31+482, 525),
		"stamp overlaps extension":             edit(31+486, 30),
		"stamp header truncated":               edit(31+486, 2588),
		"stamp raster truncated":               func(b []byte) { b[27], b[28] = 255, 255 },
		"scanline refers to image ID":          edit(23, 20),
		"scanline refers to metadata":          edit(23, 23),
		"scanline refers past file":            edit(23, 0xffffffff),
		"scanline table truncated":             edit(31+490, 2586),
		"scanline table overlaps extension":    edit(31+490, 32),
		"developer directory offset too large": edit(2593, 0xffffffff),
		"developer directory truncated":        func(b []byte) { b[2577] = 2 },
		"developer directory in extension":     edit(2593, 35),
		"developer field in extension":         edit(2581, 32),
		"developer field in header":            edit(2581, 5),
		"developer field size overflows":       edit(2585, 0xffffffff),
		"footer overlaps raster":               func(b []byte) { binary.LittleEndian.PutUint16(b[12:], 3000) },
	} {
		t.Run(name, func(t *testing.T) {
			changed := bytes.Clone(b)
			corrupt(changed)
			if _, err := parseDocument(context.Background(), changed); err == nil {
				t.Fatal("accepted invalid ranges")
			}
		})
	}
}

func TestTGAScanLineOffsetsMayBeOutOfOrder(t *testing.T) {
	b := containerImage(11, 8, []byte{0x81, 3, 0x81, 7})
	b[14] = 2 // Two rows, each encoded in two bytes.
	b = binary.LittleEndian.AppendUint32(b, 23)
	b = binary.LittleEndian.AppendUint32(b, 21)
	ext := make([]byte, 495)
	binary.LittleEndian.PutUint16(ext, 495)
	binary.LittleEndian.PutUint32(ext[490:], 25)
	b = containerFooter(append(b, ext...), 33, 0)
	if _, err := parseDocument(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(b[29:], 25) // Second pointer now points at the table.
	if _, err := parseDocument(t.Context(), b); err == nil {
		t.Fatal("accepted out-of-range second row")
	}
}

func TestTGAFooterWithoutExtension(t *testing.T) {
	b := containerFooter(containerImage(3, 8, []byte{1, 2}), 0, 0)
	d, err := parseDocument(context.Background(), b)
	if err != nil || !d.hasFooter || d.extension != nil {
		t.Fatalf("marker-only footer: %v, %v", d, err)
	}
}

func TestTGAOpaqueExtensionSizes(t *testing.T) {
	for _, n := range []int{2, 494, 510} {
		b := containerImage(3, 8, []byte{1, 2})
		ext := bytes.Repeat([]byte{0xfc}, n) // Unknown versions can use a different field layout.
		binary.LittleEndian.PutUint16(ext, uint16(n))
		b = containerFooter(append(b, ext...), 23, 0)
		d, err := parseDocument(context.Background(), b)
		if err != nil || !bytes.Equal(d.extension, ext) {
			t.Fatalf("%d-byte area: %v, %v", n, d, err)
		}
	}
}

func TestTGAParseCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := parseDocument(ctx, containerWithAreas()); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v", err)
	}
}
