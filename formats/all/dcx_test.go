package all_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

// An indexed page with its own VGA palette followed by a planar RGB page.
func dcxSample(start int) []byte {
	data := make([]byte, start)
	copy(data, "\xb1\x68\xde\x3a")
	binary.LittleEndian.PutUint32(data[4:], uint32(start))
	h := make([]byte, 128)
	copy(h, []byte{10, 5, 1, 8, 0, 0, 0, 0, 1, 0, 0, 0, 100, 0, 200, 0})
	h[65], h[66], h[68] = 1, 2, 1
	data = append(data, h...)
	data = append(data, 1, 0, 12)
	pal := make([]byte, 768)
	copy(pal[3:], []byte{255, 0, 32})
	data = append(data, pal...)
	binary.LittleEndian.PutUint32(data[8:], uint32(len(data)))
	h[8], h[10], h[65] = 0, 1, 3
	h[12], h[13], h[14] = 44, 1, 150
	data = append(data, h...)
	return append(data, 10, 0, 20, 0, 30, 0, 0xc6, 40)
}

func TestDCXPages(t *testing.T) {
	for _, start := range []int{16, 4100} {
		data := dcxSample(start)
		info, err := picsetgo.Identify(data)
		if err != nil || info.Format != "dcx" || info.Width != 2 || info.Height != 1 {
			t.Fatalf("Identify = %+v, %v", info, err)
		}
		img, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if img.Format != "dcx" || img.Meta["pageIndex"] != 0 || img.Meta["pageCount"] != 2 || img.Meta["mode"] != "indexed-8" || color.RGBAModel.Convert(img.At(0, 0)) != (color.RGBA{255, 0, 32, 255}) {
			t.Fatalf("first page = %+v", img)
		}
		c, err := picsetgo.OpenCollectionBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		pages := c.Entries()
		if len(pages) != 2 || pages[1].Kind != picsetgo.EntryPage || pages[1].SourceIndex != 1 || pages[1].Width != 1 || pages[1].Height != 2 {
			t.Fatalf("entries = %+v", pages)
		}
		if _, err := c.DecodeWithLimits(1, picsetgo.DecodeLimits{MaxHeight: 1}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Fatalf("limit = %v", err)
		}
		img, err = c.Decode(1)
		if err != nil || img.Format != "dcx" || img.Meta["pageIndex"] != 1 || img.Meta["mode"] != "rgb-24" || color.RGBAModel.Convert(img.At(0, 0)) != (color.RGBA{10, 20, 30, 255}) {
			t.Fatalf("second page = %+v, %v", img, err)
		}
		m, err := decoded.FromImage(img)
		if err != nil || m.PageIndex == nil || *m.PageIndex != 1 || m.PageCount != 2 || m.Technical.DPI == nil || m.Technical.DPI.X != 300 {
			t.Fatalf("decoded metadata = %+v, %v", m, err)
		}
	}
}

func TestDCXIndependentRasters(t *testing.T) {
	data := dcxSample(16)
	// First page declares a longer row than the two bytes before its palette.
	data[16+66] = 4
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Decode(0); err == nil {
		t.Fatal("decoded across page boundary")
	}
	if _, err := c.Decode(1); err != nil {
		t.Fatal(err)
	}
	if m, err := c.Metadata(0); err != nil || m.Technical == nil || m.Technical.PaletteSize != 256 {
		t.Fatalf("header-only metadata = %+v, %v", m, err)
	}
}

func TestDCXDirectoryErrors(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, offsets := range [][2]uint32{{0, 0}, {12, 915}, {16, 16}, {16, 100}, {16, 0xffffffff}, {915, 16}, {16, 1040}} {
		data := dcxSample(16)
		binary.LittleEndian.PutUint32(data[4:], offsets[0])
		binary.LittleEndian.PutUint32(data[8:], offsets[1])
		if _, err := picsetgo.OpenCollectionBytes(data); err == nil {
			t.Errorf("accepted offsets %v", offsets)
		}
		if _, err := r.Read(t.Context(), "dcx", bytes.NewReader(data)); err == nil {
			t.Errorf("metadata accepted offsets %v", offsets)
		}
	}
}

func TestDCXPageMetadata(t *testing.T) {
	data := dcxSample(4100)
	key, err := all.Detect(t.Context(), bytes.NewReader(data), int64(len(data)))
	if err != nil || key != "dcx" {
		t.Fatalf("Detect = %q, %v", key, err)
	}
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	first, err := c.GlobalMetadata()
	if err != nil || first.PageIndex == nil || *first.PageIndex != 0 || first.Technical.DPI == nil || *first.Technical.DPI != (metadata.Resolution{X: 100, Y: 200}) {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	m, err := c.Metadata(1)
	if err != nil || m.PageCount != 2 || m.PageIndex == nil || *m.PageIndex != 1 || m.Width != 1 || m.Height != 2 || m.Technical.BitsPerPixel != 24 || m.Technical.ColorModel != "RGB" || m.Technical.DPI == nil || *m.Technical.DPI != (metadata.Resolution{X: 300, Y: 150}) || len(m.Native) != 1 || !bytes.Equal(m.Native[0].Data, data[4999:5127]) {
		t.Fatalf("second page = %+v, %v", m, err)
	}
	original := bytes.Clone(data)
	var out bytes.Buffer
	err = c.UpdateMetadata(1, &out, metadata.Patch{{Op: metadata.Set, Field: metadata.DPI, Values: []string{"600:400"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Clone(original)
	copy(want[4999+12:], []byte{88, 2, 144, 1})
	if !bytes.Equal(data, original) || !bytes.Equal(out.Bytes(), want) {
		t.Fatal("edit changed unrelated bytes or wrong page")
	}
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	r, err = r.ForEntry("dcx", 1)
	if err != nil {
		t.Fatal(err)
	}
	var cleared bytes.Buffer
	err = r.Update(t.Context(), "dcx", bytes.NewReader(out.Bytes()), &cleared, metadata.Patch{{Op: metadata.Remove, Field: metadata.DPI}})
	if err != nil {
		t.Fatal(err)
	}
	clear(want[4999+12 : 4999+16])
	if !bytes.Equal(cleared.Bytes(), want) {
		t.Fatal("removal changed unrelated bytes")
	}
	for _, change := range []metadata.Change{
		{Op: metadata.Set, Field: metadata.DPI, Values: []string{"65536"}},
		{Op: metadata.Set, Field: metadata.DPI, Values: []string{"1.5"}},
		{Op: metadata.Set, Field: metadata.ResolutionUnit, Values: []string{"3"}},
		{Op: metadata.Set, Field: metadata.Title, Values: []string{"unsupported"}},
	} {
		out.Reset()
		if err := c.UpdateMetadata(1, &out, metadata.Patch{change}); err == nil || out.Len() != 0 {
			t.Errorf("accepted %+v", change)
		}
	}
}

func TestDCXMetadataAtStreamOffset(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	data := dcxSample(16)
	input := bytes.NewReader(append([]byte("prefix"), data...))
	if _, err := input.Seek(6, 0); err != nil {
		t.Fatal(err)
	}
	var edited bytes.Buffer
	err = r.Update(t.Context(), "dcx", input, &edited, metadata.Patch{{Op: metadata.Set, Field: metadata.YResolution, Values: []string{"400"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Clone(data)
	want[30], want[31] = 144, 1
	if !bytes.Equal(edited.Bytes(), want) {
		t.Fatal("incorrect page offset or modified X resolution")
	}
	m, err := r.Read(t.Context(), "dcx", &edited)
	if err != nil || m.Technical.DPI == nil || *m.Technical.DPI != (metadata.Resolution{X: 100, Y: 400}) {
		t.Fatal(m, err)
	}
	for _, idx := range []int{-1, 2} {
		selected, err := r.ForEntry("dcx", idx)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := selected.Update(t.Context(), "dcx", bytes.NewReader(data), &out, nil); err == nil || out.Len() != 0 {
			t.Errorf("accepted page %d", idx)
		}
	}
}

func TestDCXRejectsInvalidPageHeaders(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, idx := range []int{0, 2, 3, 65, 66} {
		data := dcxSample(16)
		data[16+idx] = 0
		if _, err := picsetgo.OpenCollectionBytes(data); err == nil {
			t.Errorf("accepted zero at header offset %d", idx)
		}
		var out bytes.Buffer
		if err := r.Update(t.Context(), "dcx", bytes.NewReader(data), &out, nil); err == nil || out.Len() != 0 {
			t.Errorf("rewrote invalid page with zero at offset %d", idx)
		}
	}
}

func TestDCXFullDirectory(t *testing.T) {
	data := make([]byte, 4100)
	copy(data, "\xb1\x68\xde\x3a")
	page := make([]byte, 130)
	copy(page, []byte{10, 5, 1, 1, 0, 0, 0, 0, 7})
	page[65], page[66] = 1, 2
	for i := range 1024 {
		binary.LittleEndian.PutUint32(data[4+4*i:], uint32(len(data)))
		data = append(data, page...)
	}
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Len() != 1024 {
		t.Fatalf("page count %d", c.Len())
	}
	last, err := c.Metadata(1023)
	if err != nil || last.PageCount != 1024 || last.PageIndex == nil || *last.PageIndex != 1023 {
		t.Fatal(last, err)
	}
}
