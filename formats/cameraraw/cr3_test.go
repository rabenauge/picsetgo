package cameraraw

import (
	"bytes"
	"context"
	"encoding/binary"
	"github.com/rabenauge/picsetgo"
	"image"
	"image/jpeg"
	"testing"
)

func rawBox(name string, payload ...[]byte) []byte {
	data := bytes.Join(payload, nil)
	h := make([]byte, 8)
	binary.BigEndian.PutUint32(h, uint32(len(data)+8))
	copy(h[4:], name)
	return append(h, data...)
}
func rawWords(words ...uint32) []byte {
	var b []byte
	for _, n := range words {
		b = binary.BigEndian.AppendUint32(b, n)
	}
	return b
}
func rawJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func containerSource(b []byte) *source {
	return &source{r: bytes.NewReader(b), size: int64(len(b)), ctx: context.Background()}
}
func cr3Brand(major, compat string) []byte {
	return rawBox("ftyp", []byte(major), rawWords(1), []byte(compat))
}

const testCanonUUID = "\x85\xc0\xb6\x87\x82\x0f\x11\xe0\x81\x11\xf4\xce\x46\x2b\x6a\x48"
const testPreviewUUID = "\xea\xf4\x2b\x5e\x1c\x98\x4b\x88\xb9\xfb\xb7\xdc\x40\x6e\x4d\x16"

func TestCR3PreviewBoxes(t *testing.T) {
	thumb := rawJPEG(t, 8, 6)
	preview := rawJPEG(t, 16, 12)
	thmb := rawBox("THMB", rawWords(0, 8<<16|6, uint32(len(thumb)), 1<<16), thumb, []byte{0, 0})
	prvw := rawBox("PRVW", rawWords(0, 1<<16|16, 12<<16|1, uint32(len(preview))), preview)
	b := bytes.Join([][]byte{cr3Brand("crx ", "isom"), rawBox("moov", rawBox("uuid", []byte(testCanonUUID), thmb)), rawBox("uuid", []byte(testPreviewUUID), rawWords(0, 1), prvw)}, nil)
	collection, err := picsetgo.OpenCollectionBytes(b)
	if err != nil || collection.Len() < 2 {
		t.Fatalf("collection: %v", err)
	}
	selected, err := collection.Decode(1)
	if err != nil || selected.Bounds().Dx() != 8 {
		t.Fatal(selected, err)
	}
	s := containerSource(b)
	format, err := identifyOther(s)
	if format != "cr3" || err != nil {
		t.Fatalf("identify = %q, %v", format, err)
	}
	d, err := parseOther(s, format)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.candidates) != 2 {
		t.Fatalf("candidates = %v", d.candidates)
	}
	for i, want := range [][]byte{thumb, preview} {
		c := d.candidates[i]
		if !bytes.Equal(b[c.offset:c.offset+c.length], want) {
			t.Fatalf("candidate %d includes wrong payload", i)
		}
	}
}
func TestCR3IdentificationNeedsCanonLayout(t *testing.T) {
	moov := rawBox("moov", rawBox("uuid", []byte(testCanonUUID), rawBox("CNCV", []byte("CanonCR3_001"))))
	for _, b := range [][]byte{cr3Brand("crx ", "isom"), append(cr3Brand("crx ", "avif"), moov...), append(cr3Brand("heic", "crx "), moov...), append(cr3Brand("isom", "mif1"), moov...)} {
		f, err := identifyOther(containerSource(b))
		if f != "" || err != nil {
			t.Fatalf("claimed %x as %q: %v", b, f, err)
		}
	}
}
func TestCR3TrackRequiresJPEGDescriptionAndLocalSample(t *testing.T) {
	pic := rawJPEG(t, 23, 17)
	brand := cr3Brand("crx ", "isom")
	makeTrack := func(codec string, offset uint32, samples uint32) []byte {
		h := make([]byte, 82)
		h[7] = 1
		h[25] = 23
		h[27] = 17
		h[79] = 3
		stsd := rawBox("stsd", rawWords(0, 1), rawBox("CRAW", h, rawBox(codec, rawWords(0))))
		stbl := rawBox("stbl", stsd, rawBox("stco", rawWords(0, 1, offset)), rawBox("stsc", rawWords(0, 1, 1, samples, 1)), rawBox("stsz", rawWords(0, 0, 1, uint32(len(pic)))))
		dref := rawBox("dref", rawWords(0, 1), rawBox("url ", rawWords(1)))
		return rawBox("trak", rawBox("mdia", rawBox("hdlr", rawWords(0, 0), []byte("vide")), rawBox("minf", rawBox("dinf", dref), stbl)))
	}
	for _, tc := range []struct {
		name, codec string
		delta       int
		samples     uint32
		want        int
	}{{"valid", "JPEG", 0, 1, 1}, {"sensor", "CMP1", 0, 1, 0}, {"outside mdat", "JPEG", -8, 1, 0}, {"inconsistent mapping", "JPEG", 0, 2, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			offset := uint32(len(brand) + 8 + tc.delta)
			b := bytes.Join([][]byte{brand, rawBox("mdat", pic), rawBox("moov", rawBox("uuid", []byte(testCanonUUID)), makeTrack(tc.codec, offset, tc.samples))}, nil)
			d, err := parseOther(containerSource(b), "cr3")
			if err != nil {
				t.Fatal(err)
			}
			if len(d.candidates) != tc.want {
				t.Fatalf("candidates = %v", d.candidates)
			}
			if tc.want == 1 {
				c := d.candidates[0]
				if !bytes.Equal(b[c.offset:c.offset+c.length], pic) {
					t.Fatal("wrong JPEG payload")
				}
			}
		})
	}
}

func TestCR3InvalidCMTDoesNotHidePreview(t *testing.T) {
	p := rawJPEG(t, 8, 6)
	thmb := rawBox("THMB", rawWords(0, 8<<16|6, uint32(len(p)), 1<<16), p)
	b := append(cr3Brand("crx ", "isom"), rawBox("moov", rawBox("uuid", []byte(testCanonUUID), rawBox("CMT1", []byte("truncated")), rawBox("free", nil), thmb))...)
	d, err := parseOther(containerSource(b), "cr3")
	if err != nil || len(d.candidates) != 1 || len(d.warnings) != 1 || d.meta["metadataOmitted"] != true {
		t.Fatalf("d=%+v err=%v", d, err)
	}
}

func TestCR3SkipsExtendedMdatAndReadsXMP(t *testing.T) {
	xmp := []byte("<x:xmpmeta/>")
	mdat := append(rawWords(1), []byte("mdat")...)
	mdat = append(mdat, rawWords(0, 4096)...)
	mdat = append(mdat, make([]byte, 4096-16)...)
	brand := cr3Brand("crx ", "isom")
	moov := rawBox("moov", rawBox("uuid", []byte(testCanonUUID), rawBox("CNCV", []byte("CanonCR3_001"))))
	b := bytes.Join([][]byte{brand, mdat, moov, rawBox("uuid", []byte(xmpUUID), xmp)}, nil)
	s := containerSource(b)
	s.r = guardedContainerReader{bytes.NewReader(b), int64(len(brand)) + 16, int64(len(brand) + 4096), t}
	id, err := identifyOther(s)
	if err != nil || id != "cr3" {
		t.Fatalf("identify = %q, %v", id, err)
	}
	d, err := parseOther(s, id)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(d.meta["xmp"].([]byte), xmp) || len(d.candidates) != 0 {
		t.Fatalf("unexpected document %+v", d)
	}
}

type guardedContainerReader struct {
	*bytes.Reader
	start, end int64
	t          *testing.T
}

func (g guardedContainerReader) ReadAt(buf []byte, pos int64) (int, error) {
	if pos < g.end && pos+int64(len(buf)) > g.start {
		g.t.Fatalf("read sensor bytes at %d for %d", pos, len(buf))
	}
	return g.Reader.ReadAt(buf, pos)
}

func TestCR3SensorInfoInMakerNote(t *testing.T) {
	// Little-endian standalone TIFF in CMT3. SensorInfo is a ushort list
	// beginning with its own byte count, then the sensor width and height.
	cmt := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0xe0, 0, 3, 0, 4, 0, 0, 0, 26, 0, 0, 0, 0, 0, 0, 0, 8, 0, 0x90, 0x18, 0xd8, 0x0f, 0, 0}
	b := rawBox("moov", rawBox("uuid", []byte(testCanonUUID), rawBox("CMT3", cmt)))
	d, err := parseOther(containerSource(b), "cr3")
	if err != nil || d.meta["sensorWidth"] != 6288 || d.meta["sensorHeight"] != 4056 {
		t.Fatalf("d=%+v err=%v", d, err)
	}
}

func FuzzCanonUUIDBoxes(f *testing.F) {
	f.Add(rawBox("CNCV", []byte("CanonCR3_001")))
	f.Add(rawBox("CMT1", []byte("II*\x00\x08\x00\x00\x00")))
	f.Add(rawBox("THMB", rawWords(0, 160<<16|120, 4, 0), []byte{0xff, 0xd8, 0xff, 0xd9}))
	f.Add(append(rawWords(1), []byte("THMB\xff\xff\xff\xff\xff\xff\xff\xff")...))
	f.Fuzz(func(t *testing.T, children []byte) {
		if len(children) > 1<<18 {
			return
		}
		buf := append(cr3Brand("crx ", "isom"), rawBox("moov", rawBox("uuid", []byte(testCanonUUID), children))...)
		d, err := parseOther(containerSource(buf), "cr3")
		if err != nil {
			return
		}
		for _, c := range d.candidates {
			if c.offset < 0 || c.offset > int64(len(buf)) || c.length <= 0 || c.length > int64(len(buf))-c.offset {
				t.Fatalf("out-of-file candidate %+v", c)
			}
		}
	})
}
