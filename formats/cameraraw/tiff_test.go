package cameraraw

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	stdtiff "golang.org/x/image/tiff"
	"io"
	"testing"
)

// Test directory values are encoded independently of the parser.
type testField struct {
	id, typ      uint16
	count, value uint32
}

func testDir(b []byte, off int, order binary.ByteOrder, fields []testField, next uint32) {
	order.PutUint16(b[off:], uint16(len(fields)))
	off += 2
	for _, f := range fields {
		order.PutUint16(b[off:], f.id)
		order.PutUint16(b[off+2:], f.typ)
		order.PutUint32(b[off+4:], f.count)
		if f.typ == 3 && f.count == 1 {
			order.PutUint16(b[off+8:], uint16(f.value))
		} else {
			order.PutUint32(b[off+8:], f.value)
		}
		off += 12
	}
	order.PutUint32(b[off:], next)
}
func rawTIFFTestSource(b []byte) *source {
	return &source{r: bytes.NewReader(b), size: int64(len(b)), ctx: context.Background()}
}
func TestTIFFDirectoriesDistinguishRenderedAndSensor(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		b := make([]byte, 1024)
		copy(b, "II")
		if order == binary.BigEndian {
			copy(b, "MM")
		}
		order.PutUint16(b[2:], 42)
		order.PutUint32(b[4:], 8)
		version := order.Uint32([]byte{1, 4, 0, 0})
		testDir(b, 8, order, []testField{{50706, 1, 4, version}, {254, 4, 1, 1}, {513, 4, 1, 700}, {514, 4, 1, 10}, {330, 4, 1, 256}, {274, 3, 1, 6}}, 512)
		testDir(b, 256, order, []testField{{262, 3, 1, 32803}, {256, 4, 1, 6016}, {257, 4, 1, 4016}, {259, 3, 1, 7}, {273, 4, 1, 900}, {279, 4, 1, 100}, {513, 4, 1, 900}, {514, 4, 1, 100}}, 0)
		testDir(b, 512, order, []testField{{254, 4, 1, 4}, {513, 4, 1, 800}, {514, 4, 1, 20}}, 0)
		d, err := parseTIFF(rawTIFFTestSource(b), "")
		if err != nil || d == nil || d.format != "dng" || len(d.candidates) != 1 || d.candidates[0].offset != 700 {
			t.Fatalf("%v: doc=%+v err=%v", order, d, err)
		}
		if d.meta["sensorWidth"] != 6016 || d.meta["sensorHeight"] != 4016 || d.meta["orientation"] != 6 {
			t.Fatalf("meta=%v", d.meta)
		}
	}
}
func TestTIFFRecognitionDoesNotFollowOrdinaryNextPage(t *testing.T) {
	b := make([]byte, 400)
	copy(b, "II*\x00\x08")
	o := binary.LittleEndian
	testDir(b, 8, o, []testField{{271, 2, 6, 304}, {513, 4, 1, 320}, {514, 4, 1, 10}}, 200)
	copy(b[304:], "NIKON\x00")
	testDir(b, 200, o, []testField{{50706, 1, 4, 0x401}}, 0)
	for _, hint := range []string{"", "nef", "dng"} {
		f, e := identifyTIFF(rawTIFFTestSource(b), hint)
		if f != "" || e != nil {
			t.Fatalf("%q: format=%s err=%v", hint, f, e)
		}
	}
}
func TestTIFFRejectsMalformedDNGVersionAndCycles(t *testing.T) {
	b := make([]byte, 100)
	copy(b, "II*\x00\x08")
	o := binary.LittleEndian
	testDir(b, 8, o, []testField{{50706, 4, 1, 1}}, 0)
	f, e := identifyTIFF(rawTIFFTestSource(b), "")
	if f != "" || e != nil {
		t.Fatalf("format=%q err=%v", f, e)
	}
	testDir(b, 8, o, []testField{{50706, 1, 4, 1}}, 8)
	if d, e := parseTIFF(rawTIFFTestSource(b), ""); e == nil || d == nil {
		t.Fatalf("cycle accepted: doc=%+v err=%v", d, e)
	}
}

func TestRenderedTIFFReadsDiscontiguousStrips(t *testing.T) {
	b := make([]byte, 1024)
	copy(b, "MM\x00*")
	o := binary.BigEndian
	o.PutUint32(b[4:], 8)
	testDir(b, 8, o, []testField{{50706, 1, 4, 0x01040000}, {254, 4, 1, 1}, {256, 4, 1, 1}, {257, 4, 1, 2}, {258, 3, 3, 400}, {259, 3, 1, 1}, {262, 3, 1, 2}, {273, 4, 2, 420}, {277, 3, 1, 3}, {278, 4, 1, 1}, {279, 4, 2, 440}}, 0)
	copy(b[400:], []byte{0, 8, 0, 8, 0, 8})
	o.PutUint32(b[420:], 900)
	o.PutUint32(b[424:], 650)
	o.PutUint32(b[440:], 3)
	o.PutUint32(b[444:], 3)
	copy(b[900:], []byte{0x11, 0x22, 0x33})
	copy(b[650:], []byte{0x44, 0x55, 0x66})
	d, e := parseTIFF(rawTIFFTestSource(b), "")
	if e != nil || d == nil || len(d.candidates) != 1 {
		t.Fatalf("expected RGB preview: doc=%+v err=%v", d, e)
	}
	r, n, e := d.candidates[0].raster()
	if e != nil {
		t.Fatal(e)
	}
	img, e := stdtiff.Decode(io.NewSectionReader(r, 0, n))
	if e != nil {
		t.Fatal(e)
	}
	rr, gg, bb, _ := img.At(0, 1).RGBA()
	if rr != 0x4444 || gg != 0x5555 || bb != 0x6666 {
		t.Fatalf("last pixel %x %x %x", rr, gg, bb)
	}
}

func TestTIFFRejectsPreviewPointingInsideSensorStrip(t *testing.T) {
	b := make([]byte, 1600)
	copy(b, "II*\x00\x08")
	o := binary.LittleEndian
	testDir(b, 8, o, []testField{{50706, 1, 4, 0x401}, {254, 4, 1, 1}, {513, 4, 1, 712}, {514, 4, 1, 400}, {330, 4, 1, 256}}, 0)
	testDir(b, 256, o, []testField{{262, 3, 1, 32803}, {273, 4, 1, 700}, {279, 4, 1, 800}}, 0)
	d, err := parseTIFF(rawTIFFTestSource(b), "")
	if err != nil || d == nil || len(d.candidates) != 0 || len(d.warnings) == 0 {
		t.Fatalf("sensor overlap allowed: doc=%+v err=%v", d, err)
	}
}

func TestTIFFMalformedPreviewReportsCause(t *testing.T) {
	b := make([]byte, 100)
	copy(b, "II*\x00\x08")
	testDir(b, 8, binary.LittleEndian, []testField{{50706, 1, 4, 0x401}, {513, 4, 1, 90}, {514, 4, 1, 64}}, 0)
	_, err := Decode(bytes.NewReader(b))
	if !errors.Is(err, ErrNoPreview) || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("out-of-range preview: %v", err)
	}
}

func TestBadSubIFDAndOverlongTextAllowValidSibling(t *testing.T) {
	b := make([]byte, 1024)
	copy(b, "II*\x00\x08")
	o := binary.LittleEndian
	testDir(b, 8, o, []testField{{50706, 1, 4, 0x401}, {330, 4, 2, 200}, {272, 2, 5000, 970}}, 0)
	o.PutUint32(b[200:], 1023)
	o.PutUint32(b[204:], 300)
	testDir(b, 300, o, []testField{{513, 4, 1, 700}, {514, 4, 1, 64}}, 0)
	d, err := parseTIFF(rawTIFFTestSource(b), "")
	if err != nil || d == nil || len(d.candidates) != 1 || len(d.warnings) < 2 || d.meta["metadataOmitted"] != true {
		t.Fatalf("damaged optional fields: doc=%+v err=%v", d, err)
	}
}

func TestLargeGenericFirstDirectoryDefersToTIFF(t *testing.T) {
	b := make([]byte, 64)
	copy(b, "II*\x00\x08")
	binary.LittleEndian.PutUint16(b[8:], 65000)
	f, err := identifyTIFF(rawTIFFTestSource(b), "")
	if f != "" || err != nil {
		t.Fatalf("claimed oversized generic TIFF: %s %v", f, err)
	}
}

func TestNikonRAWFamilyUsesSensorAndModel(t *testing.T) {
	for _, tc := range []struct{ model, hint, want string }{
		{"NIKON D750", "", "nef"}, {"COOLPIX P1000", "", "nrw"}, {"COOLPIX A", "", "nef"},
		{"unknown camera", "", ""}, {"unknown camera", "nrw", "nrw"},
	} {
		b := make([]byte, 1024)
		copy(b, "II*\x00\x08")
		o := binary.LittleEndian
		testDir(b, 8, o, []testField{{259, 3, 1, 6}, {271, 2, 6, 400}, {272, 2, uint32(len(tc.model) + 1), 430}, {330, 4, 1, 256}}, 0)
		copy(b[400:], "NIKON\x00")
		copy(b[430:], tc.model)
		testDir(b, 256, o, []testField{{256, 4, 1, 32}, {257, 4, 1, 16}, {262, 3, 1, 32803}, {273, 4, 1, 600}, {279, 4, 1, 300}}, 0)
		f, err := identifyTIFF(rawTIFFTestSource(b), tc.hint)
		if f != tc.want || err != nil {
			t.Errorf("%s hint %q: got %s err %v", tc.model, tc.hint, f, err)
		}
		testDir(b, 256, o, []testField{{262, 3, 1, 32803}}, 0)
		f, err = identifyTIFF(rawTIFFTestSource(b), tc.hint)
		if f != "" || err != nil {
			t.Fatalf("claimed incomplete sensor as %s", f)
		}
	}
}
func TestLegacyPanasonicRAWDoesNotMasqueradeAsRW2(t *testing.T) {
	b := make([]byte, 200)
	copy(b, "IIU\x00\x18")
	testDir(b, 24, binary.LittleEndian, []testField{{2, 3, 1, 10}, {3, 3, 1, 10}}, 0)
	f, e := identifyTIFF(rawTIFFTestSource(b), "")
	if f != "" || e != nil {
		t.Fatalf("legacy RAW identified as %s, err %v", f, e)
	}
}

func TestTIFFJPEGStripMustRepresentWholePreview(t *testing.T) {
	b := make([]byte, 1500)
	copy(b, "II*\x00\x08")
	o := binary.LittleEndian
	stream := sampleJPEG(8, 4)
	copy(b[400:], stream)
	testDir(b, 8, o, []testField{{50706, 1, 4, 0x401}, {254, 4, 1, 1}, {256, 4, 1, 16}, {257, 4, 1, 8}, {262, 3, 1, 6}, {259, 3, 1, 7}, {277, 3, 1, 3}, {273, 4, 1, 400}, {279, 4, 1, uint32(len(stream))}}, 0)
	_, err := Decode(bytes.NewReader(b))
	if !errors.Is(err, ErrNoPreview) {
		t.Fatalf("JPEG strip is smaller than the directory: %v", err)
	}
}
