package jpegxr

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"github.com/rabenauge/picsetgo"
	"image"
	"image/color"
	"io"
	"os"
	"testing"
	"testing/iotest"
)

type testEntry struct {
	tag, kind    uint16
	count, value uint32
}

// testContainer places the GUID before the IFD, as the reference encoder does.
func testContainer(guid string, entries ...testEntry) []byte {
	const ifdOffset = 24
	header := make([]byte, ifdOffset+2+12*len(entries)+4)
	copy(header, "II\xbc\x01")
	binary.LittleEndian.PutUint32(header[4:], ifdOffset)
	pixelGUID, err := hex.DecodeString(guid)
	if err != nil || len(pixelGUID) != 16 {
		panic("invalid test pixel GUID")
	}
	copy(header[8:], pixelGUID)
	binary.LittleEndian.PutUint16(header[ifdOffset:], uint16(len(entries)))
	for i, entry := range entries {
		field := header[ifdOffset+2+i*12:]
		binary.LittleEndian.PutUint16(field, entry.tag)
		binary.LittleEndian.PutUint16(field[2:], entry.kind)
		binary.LittleEndian.PutUint32(field[4:], entry.count)
		binary.LittleEndian.PutUint32(field[8:], entry.value)
	}
	return header
}

const testGray16GUID = "24c3dd6f034efe4bb1853d77768dc90b"
const testRGBAGUID = "24c3dd6f034efe4bb1853d77768dc90f"

func testPrimaryEntries() []testEntry {
	return []testEntry{
		{0xbc01, 1, 16, 8},
		{0xbc02, 1, 1, 4},
		{0xbc80, 3, 1, 19},
		{0xbc81, 4, 1, 11},
		{0xbcc0, 4, 1, 102},
		{0xbcc1, 4, 1, 32},
	}
}

func TestJPEGXRConfigLeavesCodestreamUnread(t *testing.T) {
	header := testContainer(testGray16GUID, testPrimaryEntries()...)
	const codestream = "WMPHOTO\x00compressed pixels await"
	for _, version := range []byte{0, 1} {
		header[3] = version
		for _, forwardOnly := range []bool{false, true} {
			data := bytes.NewReader(append(bytes.Clone(header), codestream...))
			var source io.Reader = data
			if forwardOnly {
				source = iotest.OneByteReader(data)
			}
			cfg, err := DecodeConfig(source)
			if err != nil || cfg != (image.Config{ColorModel: color.Gray16Model, Width: 11, Height: 19}) {
				t.Fatalf("DecodeConfig version %d (forward-only %t) = %+v, %v", version, forwardOnly, cfg, err)
			}
			rest, err := io.ReadAll(data)
			if err != nil || string(rest) != codestream {
				t.Fatalf("unread codestream = %q, %v", rest, err)
			}
		}
	}
}

func TestJPEGXRConfigRejectsInvalidIFD(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func([]testEntry) []testEntry
	}{
		{"missing image byte count", func(e []testEntry) []testEntry { return e[:5] }},
		{"duplicate tag", func(e []testEntry) []testEntry { e[1] = e[0]; return e }},
		{"wrong pixel GUID type", func(e []testEntry) []testEntry { e[0].kind = 3; return e }},
		{"pixel GUID overlaps IFD", func(e []testEntry) []testEntry { e[0].value = 24; return e }},
		{"pixel GUID overlaps codestream", func(e []testEntry) []testEntry { e[0].value = 102; return e }},
		{"zero width", func(e []testEntry) []testEntry { e[2].value = 0; return e }},
		{"oversized dimensions", func(e []testEntry) []testEntry { e[2].value = 60000; e[3].value = 60000; return e }},
		{"image offset overlaps IFD", func(e []testEntry) []testEntry { e[4].value = 28; return e }},
		{"image offset over limit", func(e []testEntry) []testEntry { e[4].value = 0xffffffff; return e }},
		{"image length over limit", func(e []testEntry) []testEntry { e[5].value = 0xffffffff; return e }},
		{"orphan alpha byte count", func(e []testEntry) []testEntry { return append(e, testEntry{0xbcc3, 4, 1, 32}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := testContainer(testGray16GUID, tc.edit(testPrimaryEntries())...)
			cfg, err := DecodeConfig(bytes.NewReader(data))
			if err == nil || cfg != (image.Config{}) {
				t.Fatalf("DecodeConfig = %+v, %v", cfg, err)
			}
		})
	}
}

func TestJPEGXRContainerCodeStreamRanges(t *testing.T) {
	for _, tc := range []struct {
		name                                string
		imageCount, alphaOffset, alphaCount uint32
		wantAlphaStart, wantAlphaEnd        int64
		wantErr                             bool
	}{
		{"count", 32, 158, 32, 158, 190, false},
		{"zero placeholders for interleaved alpha", 32, 0, 0, 0, 0, false},
		{"zero count for a separate alpha plane", 32, 158, 0, 0, 0, true},
		{"reference encoder end offset", 32, 158, 190, 158, 190, false},
		{"overlapping streams", 32, 140, 32, 0, 0, true},
		{"declared alpha past EOF", 32, 158, 191, 0, 0, true},
		{"declared image past EOF", 100, 158, 32, 0, 0, true},
		{"image count to EOF overlaps alpha", 0, 158, 32, 0, 0, true},
		{"alpha before image and image count to EOF", 0, 126, 24, 126, 150, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries := testPrimaryEntries()
			entries[4].value = 126
			if tc.alphaOffset == 126 {
				entries[4].value = 150
			}
			entries[5].value = tc.imageCount
			entries = append(entries, testEntry{0xbcc2, 4, 1, tc.alphaOffset}, testEntry{0xbcc3, 4, 1, tc.alphaCount})
			data := append(testContainer(testRGBAGUID, entries...), make([]byte, 64)...)
			c, err := readContainer(bytes.NewReader(data), int64(len(data)))
			if (err != nil) != tc.wantErr {
				t.Fatalf("readContainer error = %v, want error %t", err, tc.wantErr)
			}
			if err == nil && (c.alpha.start != tc.wantAlphaStart || c.alpha.end != tc.wantAlphaEnd) {
				t.Fatalf("alpha span = %+v, want [%d,%d)", c.alpha, tc.wantAlphaStart, tc.wantAlphaEnd)
			}
		})
	}
}

func TestJPEGXRFloatConfig(t *testing.T) {
	for _, guid := range []string{
		"24c3dd6f034efe4bb1853d77768dc93e", // 16bppGrayHalf
		"24c3dd6f034efe4bb1853d77768dc911", // 32bppGrayFloat
		"24c3dd6f034efe4bb1853d77768dc93b", // 48bppRGBHalf
		"24c3dd6f034efe4bb1853d77768dc91b", // 128bppRGBFloat
		"24c3dd6f034efe4bb1853d77768dc93a", // 64bppRGBAHalf
		"24c3dd6f034efe4bb1853d77768dc919", // 128bppRGBAFloat
	} {
		data := testContainer(guid, testPrimaryEntries()...)
		cfg, err := DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg != (image.Config{ColorModel: color.NRGBA64Model, Width: 11, Height: 19}) {
			t.Errorf("DecodeConfig on %s = %+v, %v", guid, cfg, err)
		}
	}
}

func TestJPEGXRUnsupportedPixelFormat(t *testing.T) {
	data := testContainer("24c3dd6f034efe4bb1853d77768dc913", testPrimaryEntries()...)
	if _, err := DecodeConfig(bytes.NewReader(data)); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("DecodeConfig unsupported format = %v", err)
	}
}

func TestJPEGXROrientation(t *testing.T) {
	raw := &image.Gray{Pix: []byte{1, 2, 3, 4, 5, 6}, Stride: 3, Rect: image.Rect(0, 0, 3, 2)}
	for orientation, want := range [][]byte{
		{1, 2, 3, 4, 5, 6},
		{4, 5, 6, 1, 2, 3},
		{3, 2, 1, 6, 5, 4},
		{6, 5, 4, 3, 2, 1},
		{4, 1, 5, 2, 6, 3},
		{6, 3, 5, 2, 4, 1},
		{1, 4, 2, 5, 3, 6},
		{3, 6, 2, 5, 1, 4},
	} {
		decoded, err := orient(raw, orientation)
		if err != nil {
			t.Fatal(err)
		}
		got := decoded.(*image.Gray)
		width, height := 3, 2
		if orientation >= 4 {
			width, height = height, width
		}
		if got.Rect.Dx() != width || got.Rect.Dy() != height || !bytes.Equal(got.Pix, want) {
			t.Errorf("orientation %d = bounds %v, pixels %v", orientation, got.Rect, got.Pix)
		}
	}
}

func FuzzJPEGXRContainer(f *testing.F) {
	f.Add(testContainer(testGray16GUID, testPrimaryEntries()...))
	f.Add([]byte("II\xbc\x01\x18\x00\x00\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = readContainer(bytes.NewReader(data), int64(len(data)))
		_, _ = DecodeConfig(iotest.HalfReader(bytes.NewReader(data)))
	})
}

func FuzzJPEGXRIFD(f *testing.F) {
	header := testContainer(testGray16GUID, testPrimaryEntries()...)
	f.Add(header, uint16(24))
	f.Add([]byte{0xff, 0xff, 0x00, 0x00}, uint16(0))
	f.Fuzz(func(t *testing.T, data []byte, offset uint16) {
		_, _, _ = readIFD(bytes.NewReader(data), int64(offset), int64(len(data)))
	})
}

func TestCollectionPages(t *testing.T) {
	b, err := os.ReadFile("testdata/gray-spatial.wdp")
	if err != nil {
		t.Fatal(err)
	}
	start := int(binary.LittleEndian.Uint32(b[4:]))
	end := start + 2 + int(binary.LittleEndian.Uint16(b[start:]))*12
	if len(b)%2 != 0 {
		b = append(b, 0)
	}
	next := len(b)
	b = append(b, b[start:end+4]...)
	binary.LittleEndian.PutUint32(b[end:], uint32(next))
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil || c.Len() != 2 {
		t.Fatalf("pages: %v", err)
	}
	if _, err = c.Decode(1); err != nil {
		t.Fatal(err)
	}
}
