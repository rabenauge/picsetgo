package cameraraw_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/cameraraw"
)

type sensorGuard struct {
	*bytes.Reader
	start, end int64
}

func (r sensorGuard) ReadAt(buf []byte, off int64) (int, error) {
	if off < r.end && off+int64(len(buf)) > r.start {
		return 0, fmt.Errorf("read intersects sensor strip at %d", off)
	}
	return r.Reader.ReadAt(buf, off)
}

func TestRegistryNikonCaptureAndPreviews(t *testing.T) {
	data := testfixture.ReadGzip(t, "../../testimgs/cameraraw/nikon-d2h.nef.gz", 3236017)
	const prefix = "envelope"
	src := sensorGuard{
		Reader: bytes.NewReader(append([]byte(prefix), data...)),
		start:  174684 + int64(len(prefix)),
		end:    int64(len(prefix) + len(data)),
	}
	if _, err := src.Seek(int64(len(prefix)), io.SeekStart); err != nil {
		t.Fatal(err)
	}
	reg := &metadata.Registry{}
	if err := reg.Register(cameraraw.Adapter{}); err != nil {
		t.Fatal(err)
	}
	caps, err := reg.Capabilities("cameraraw")
	if err != nil || !caps.CanRead || caps.CanRewriteLosslessly {
		t.Fatalf("capabilities = %+v, %v", caps, err)
	}

	m, err := reg.Read(t.Context(), "cameraraw", src)
	if err != nil {
		t.Fatal(err)
	}
	if m.Format != "cameraraw" || m.Variant != "nef" || m.Width != 2496 || m.Height != 1648 {
		t.Fatalf("format and sensor dimensions = %s/%s %dx%d", m.Format, m.Variant, m.Width, m.Height)
	}
	if m.Technical == nil || m.Technical.FileSize != int64(len(data)) || m.Technical.MIMEType != "image/x-nikon-nef" || m.Technical.BitDepth != 12 || m.Technical.ColorModel != "CFA" {
		t.Fatal(m.Technical)
	}
	c := m.Camera
	if c == nil || c.SensorWidth != 2496 || c.SensorHeight != 1648 || c.SensorResolution != 2496*1648 {
		t.Fatalf("sensor = %+v", c)
	}
	if c == nil || c.Make != "NIKON CORPORATION" || c.Model != "NIKON D2H" || c.ISO != 200 ||
		c.DateTimeOriginal != "2005:09:24 13:23:28" || c.OffsetTimeOriginal != "" ||
		c.ExposureTime == nil || *c.ExposureTime != 0.002 || c.FNumber == nil || *c.FNumber != 8 ||
		c.FocalLength == nil || *c.FocalLength != 28 {
		t.Fatalf("capture = %+v", c)
	}
	if len(m.Previews) != 2 {
		t.Fatalf("previews = %+v", m.Previews)
	}
	p, thumbnail := m.Previews[0], m.Previews[1]
	if p.Format != "jpeg" || p.Source != "Nikon.PreviewIFD" || p.Width != 570 || p.Height != 375 ||
		p.Offset == nil || *p.Offset != 8256 || p.Size != 108601 {
		t.Fatalf("JPEG preview = %+v", p)
	}
	if thumbnail.Format != "tiff" || thumbnail.Width != 160 || thumbnail.Height != 120 || thumbnail.Offset != nil || thumbnail.Size != 0 {
		t.Fatalf("TIFF preview = %+v", thumbnail)
	}
	if pos, err := src.Seek(0, io.SeekCurrent); err != nil || pos != int64(len(prefix)) {
		t.Fatalf("seekable input position = %d, %v", pos, err)
	}
	var out bytes.Buffer
	patch := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"changed"}}}
	if err := reg.Update(t.Context(), "cameraraw", src, &out, patch); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
		t.Fatalf("write = %v, output bytes=%d", err, out.Len())
	}
}

func TestRAFReadsEXIFWithoutDecodingPreview(t *testing.T) {
	exif := make([]byte, 70)
	copy(exif, "II*\x00\x08\x00\x00\x00")
	le := binary.LittleEndian
	le.PutUint16(exif[8:], 2)
	// IFD0 Orientation=6 and a pointer to the capture EXIF IFD.
	writeTag(exif[10:22], 274, 3, 1, 6)
	writeTag(exif[22:34], 34665, 4, 1, 38)
	le.PutUint16(exif[38:], 1)
	writeTag(exif[40:52], 36881, 2, 7, 56)
	copy(exif[56:], "+02:00\x00")

	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewGray(image.Rect(0, 0, 5, 3)), nil); err != nil {
		t.Fatal(err)
	}
	// Keep the JPEG through its SOS header but omit all encoded pixel rows.
	pixels := encoded.Bytes()
	sos := bytes.Index(pixels, []byte{0xff, 0xda})
	if sos < 0 {
		t.Fatal("JPEG is missing SOS")
	}
	codedEnd := sos + 2 + int(binary.BigEndian.Uint16(pixels[sos+2:]))
	jpg := append([]byte{0xff, 0xd8, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+8))...)
	jpg = append(jpg, "Exif\x00\x00"...)
	jpg = append(jpg, exif...)
	jpg = append(jpg, pixels[2:codedEnd]...)
	if _, err := jpeg.Decode(bytes.NewReader(jpg)); err == nil {
		t.Fatal("test preview unexpectedly decodes pixels")
	}
	raf := make([]byte, 108)
	copy(raf, "FUJIFILMCCD-RAW ")
	copy(raf[28:60], "Fixture Camera")
	binary.BigEndian.PutUint32(raf[84:], 108)
	binary.BigEndian.PutUint32(raf[88:], uint32(len(jpg)))
	raf = append(raf, jpg...)
	m, err := (cameraraw.Adapter{Family: ".RAF"}).Read(t.Context(), bytes.NewBuffer(raf))
	if err != nil {
		t.Fatal(err)
	}
	if m.Variant != "raf" || m.Width != 0 || m.Height != 0 || m.Camera == nil ||
		m.Camera.Make != "FUJIFILM" || m.Camera.Model != "Fixture Camera" || m.Camera.OffsetTimeOriginal != "+02:00" {
		t.Fatalf("RAF result = %+v", m)
	}
	if len(m.Previews) != 1 {
		t.Fatalf("previews = %+v", m.Previews)
	}
	p := m.Previews[0]
	if p.Width != 5 || p.Height != 3 || p.Orientation != 6 || p.Offset == nil || *p.Offset != 108 {
		t.Fatalf("RAF JPEG preview = %+v", p)
	}
	if len(m.Native) != 1 || m.Native[0].Standard != "EXIF" || !bytes.Equal(m.Native[0].Data, exif) {
		t.Fatalf("native EXIF not preserved: %+v", m.Native)
	}
	var fields map[string]any
	if err := json.Unmarshal(m.DecoderFields, &fields); err != nil {
		t.Fatal(err)
	}
	if _, duplicate := fields["exif"]; duplicate {
		t.Fatal("EXIF was also serialized into decoder fields")
	}
}

func writeTag(dst []byte, tag, kind uint16, count, value uint32) {
	le := binary.LittleEndian
	le.PutUint16(dst, tag)
	le.PutUint16(dst[2:], kind)
	le.PutUint32(dst[4:], count)
	le.PutUint32(dst[8:], value)
}

func TestNativePacketsAndCaptureFallbackAcrossPreviewSources(t *testing.T) {
	const recent = "2026:12:07 10:00:00"
	const other = "2026:12:06 10:00:00"
	large := previewJPEG(t, 6, 4)
	large = jpegAPP1(large, "Exif\x00\x00", captureEXIF(recent, "", 0))
	small := previewJPEG(t, 2, 1)
	small = jpegAPP1(small, "Exif\x00\x00", captureEXIF(other, "+02:00", 400))
	const xmpLabel = "http://ns.adobe.com/xap/1.0/\x00"
	small = jpegAPP1(small, xmpLabel, []byte("<small/>"))
	rootXMP := []byte("<root/>")
	const largeOffset = 256
	smallOffset := largeOffset + len(large)

	src := make([]byte, largeOffset)
	copy(src, "II*\x00\x08\x00\x00\x00")
	le := binary.LittleEndian
	le.PutUint16(src[8:], 4)
	writeTag(src[10:22], 513, 4, 1, largeOffset)
	writeTag(src[22:34], 514, 4, 1, uint32(len(large)))
	writeTag(src[34:46], 700, 1, uint32(len(rootXMP)), 200)
	writeTag(src[46:58], 50706, 1, 4, 0x401)
	le.PutUint32(src[58:], 64)
	le.PutUint16(src[64:], 2)
	writeTag(src[66:78], 513, 4, 1, uint32(smallOffset))
	writeTag(src[78:90], 514, 4, 1, uint32(len(small)))
	copy(src[200:], rootXMP)
	src = append(src, large...)
	src = append(src, small...)

	m, err := (cameraraw.Adapter{}).Read(t.Context(), bytes.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if m.Camera == nil || m.Camera.DateTimeOriginal != recent || m.Camera.OffsetTimeOriginal != "" || m.Camera.ISO != 400 {
		t.Fatalf("capture combined unrelated timestamps or missed fallback ISO: %+v", m.Camera)
	}
	native := make(map[string]string)
	for _, block := range m.Native {
		if block.Standard == "XMP" {
			native[block.Source] = string(block.Data)
		}
	}
	const smallSource = "IFD0.next.JPEGInterchangeFormat"
	if s := m.SourcesFor(metadata.DateTimeOriginal); len(s) != 2 || !s[0].Selected || s[0].Values[0] != recent ||
		s[1].Source != smallSource || s[1].Values[0] != other || len(m.Conflicts) != 1 || m.Conflicts[0] != metadata.DateTimeOriginal {
		t.Fatal(s, m.Conflicts)
	}
	if s := m.SourcesFor(metadata.OffsetTimeOriginal); len(s) != 1 || s[0].Selected {
		t.Fatal("offset of another timestamp selected", s)
	}
	if len(native) != 2 || native["container"] != string(rootXMP) || native[smallSource] != "<small/>" {
		t.Fatalf("XMP sources = %q", native)
	}
	if len(m.Warnings) != 1 || !strings.Contains(m.Warnings[0], smallSource+" EXIF: omitting fNumber") {
		t.Fatalf("EXIF validation warnings = %v", m.Warnings)
	}
}

func captureEXIF(date, zone string, iso uint32) []byte {
	b := make([]byte, 128)
	copy(b, "II*\x00\x08\x00\x00\x00")
	le := binary.LittleEndian
	le.PutUint16(b[8:], 1)
	writeTag(b[10:22], 34665, 4, 1, 32)
	pos := 34
	if iso != 0 {
		writeTag(b[pos:pos+12], 33437, 5, 1, 120) // 0/0 produces a warning.
		pos += 12
		writeTag(b[pos:pos+12], 34855, 3, 1, iso)
		pos += 12
	}
	writeTag(b[pos:pos+12], 36867, 2, uint32(len(date)+1), 88)
	pos += 12
	if zone != "" {
		writeTag(b[pos:pos+12], 36881, 2, uint32(len(zone)+1), 108)
		pos += 12
	}
	le.PutUint16(b[32:], uint16((pos-34)/12))
	copy(b[88:], date)
	copy(b[108:], zone)
	return b
}

func previewJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := jpeg.Encode(&out, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func jpegAPP1(jpeg []byte, label string, payload []byte) []byte {
	out := []byte{0xff, 0xd8, 0xff, 0xe1}
	out = binary.BigEndian.AppendUint16(out, uint16(len(label)+len(payload)+2))
	out = append(out, label...)
	out = append(out, payload...)
	return append(out, jpeg[2:]...)
}

func TestEpsonRangeRequiresUnchangedJPEG(t *testing.T) {
	jpg := previewJPEG(t, 6, 4)
	const xmpLabel = "http://ns.adobe.com/xap/1.0/\x00"
	jpg = jpegAPP1(jpg, xmpLabel, []byte("<epson/>"))
	const off = 128
	b := make([]byte, off, off+len(jpg))
	copy(b, "II*\x00\x08\x00\x00\x00")
	le := binary.LittleEndian
	le.PutUint16(b[8:], 2)
	writeTag(b[10:22], 34665, 4, 1, 40)
	writeTag(b[22:34], 50706, 1, 4, 0x401)
	le.PutUint16(b[40:], 1)
	writeTag(b[42:54], 37500, 7, 26, 64)
	copy(b[64:], "EPSON\x00\x00\x00")
	le.PutUint16(b[72:], 1)
	writeTag(b[74:86], 0x280, 7, uint32(len(jpg)), off)
	b = append(b, jpg...)

	for _, marker := range []byte{0xff, 0xee} {
		b[off] = marker
		m, err := (cameraraw.Adapter{}).Read(t.Context(), bytes.NewReader(b))
		if err != nil || len(m.Previews) != 1 {
			t.Fatalf("preview with marker %x: %+v, %v", marker, m, err)
		}
		p := m.Previews[0]
		if marker == 0xff && (p.Offset == nil || *p.Offset != off || p.Size != int64(len(jpg))) {
			t.Fatalf("original JPEG range = %+v", p)
		}
		if marker == 0xee && (p.Offset != nil || p.Size != 0) {
			t.Fatalf("repaired JPEG was exposed as an original range: %+v", p)
		}
		if len(m.Native) != 1 || string(m.Native[0].Data) != "<epson/>" || m.Native[0].Source != p.Source {
			t.Fatalf("JPEG XMP was skipped: %+v", m.Native)
		}
	}
}

func TestRecognizedDNGWithoutPreview(t *testing.T) {
	b := make([]byte, 64)
	copy(b, "II*\x00\x08\x00\x00\x00")
	// The declared JPEG lies outside the file. The DNG version and capture
	// metadata can still be inspected, with the malformed preview reported.
	binary.LittleEndian.PutUint16(b[8:], 3)
	writeTag(b[10:22], 50706, 1, 4, 0x401)
	writeTag(b[22:34], 513, 4, 1, 60)
	writeTag(b[34:46], 514, 4, 1, 32)
	m, err := (cameraraw.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Variant != "dng" || len(m.Previews) != 0 || m.Camera != nil || len(m.Warnings) == 0 {
		t.Fatalf("DNG result = %+v, %v", m, err)
	}
	if _, err := (cameraraw.Adapter{Family: "nef"}).Read(t.Context(), bytes.NewReader(b)); err == nil {
		t.Fatal("mismatched family was accepted")
	}
	writeTag(b[10:22], 256, 4, 1, 40)
	if _, err := (cameraraw.Adapter{}).Read(t.Context(), bytes.NewReader(b)); err == nil {
		t.Fatal("ordinary TIFF was accepted as camera RAW")
	}
}

func TestCanceledRead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (cameraraw.Adapter{}).Read(ctx, bytes.NewReader(nil)); !errors.Is(err, context.Canceled) {
		t.Fatalf("read returned %v, want context cancellation", err)
	}
}

type stalledStream struct{ remaining int }

func (s *stalledStream) Read([]byte) (int, error) {
	if s.remaining == 0 {
		return 0, io.EOF
	}
	s.remaining--
	return 0, nil
}

func TestStalledStream(t *testing.T) {
	for _, src := range []io.Reader{
		&stalledStream{remaining: 101},
		struct {
			io.Reader
			io.Seeker
		}{&stalledStream{remaining: 101}, bytes.NewReader(make([]byte, 16))},
	} {
		_, err := (cameraraw.Adapter{}).Read(t.Context(), src)
		if !errors.Is(err, io.ErrNoProgress) {
			t.Fatalf("read returned %v, want io.ErrNoProgress", err)
		}
	}
}

func TestDNGPhotoFields(t *testing.T) {
	b := make([]byte, 128)
	copy(b, "II*\x00\x08\x00\x00\x00")
	binary.LittleEndian.PutUint16(b[8:], 7)
	writeTag(b[10:], 50706, 1, 4, 0x401)
	writeTag(b[22:], 42033, 2, 4, 0x434241)
	writeTag(b[34:], 42035, 2, 4, 0x5a5958)
	writeTag(b[46:], 42037, 2, 4, 0x333231)
	writeTag(b[58:], 37385, 3, 1, 0)
	writeTag(b[70:], 274, 3, 1, 6)
	writeTag(b[82:], 40961, 3, 1, 1)
	m, err := (cameraraw.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Camera == nil || m.Camera.SerialNumber != "ABC" || m.Camera.LensMake != "XYZ" || m.Camera.LensSerialNumber != "123" || m.Camera.Flash == nil || *m.Camera.Flash != 0 || m.Technical == nil || m.Technical.Orientation != 6 || m.Technical.ColorSpace != 1 {
		t.Fatal(m, err)
	}
}

func TestDNGSettingsAndPosition(t *testing.T) {
	const xmp = `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:photoshop="http://ns.adobe.com/photoshop/1.0/" photoshop:City="Hamburg"/></rdf:RDF>`
	b := make([]byte, 320)
	copy(b, "II*\x00\x08\x00\x00\x00")
	le := binary.LittleEndian
	le.PutUint16(b[8:], 9)
	writeTag(b[10:], 50706, 1, 4, 0x401)
	writeTag(b[22:], 0xa403, 3, 1, 0)
	writeTag(b[34:], 0xa405, 3, 1, 45)
	writeTag(b[46:], 0x9204, 10, 1, 128)
	writeTag(b[58:], 0x9206, 5, 1, 136)
	writeTag(b[70:], 0x9207, 3, 1, 0)
	writeTag(b[82:], 0x8822, 3, 1, 2)
	writeTag(b[94:], 0x8825, 4, 1, 144)
	writeTag(b[106:], 700, 1, uint32(len(xmp)), 320)
	b = append(b, xmp...)
	le.PutUint32(b[128:], 0xffffffff)
	le.PutUint32(b[132:], 2)
	le.PutUint32(b[136:], 3)
	le.PutUint32(b[140:], 2)
	le.PutUint16(b[144:], 6)
	writeTag(b[146:], 1, 2, 2, 'S')
	writeTag(b[158:], 2, 5, 3, 224)
	writeTag(b[170:], 3, 2, 2, 'E')
	writeTag(b[182:], 4, 5, 3, 248)
	writeTag(b[194:], 5, 1, 1, 1)
	writeTag(b[206:], 6, 5, 1, 272)
	for i, n := range []uint32{33, 30, 0, 151, 15, 0, 7} {
		le.PutUint32(b[224+i*8:], n)
		le.PutUint32(b[228+i*8:], 1)
	}
	m, err := (cameraraw.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[metadata.Field]string{"whiteBalance": "0", "meteringMode": "0", "exposureProgram": "2", "focalLength35mm": "45", "exposureCompensation": "-0.5", "focusDistance": "1.5", "gpsLatitude": "-33.5", "gpsLongitude": "151.25", "gpsAltitude": "-7", "city": "Hamburg"} {
		if v := m.Fields[key]; len(v) != 1 || v[0] != want {
			t.Errorf("%s=%v want %s", key, v, want)
		}
	}
	le.PutUint32(b[132:], 0)
	le.PutUint32(b[228:], 0)
	m, err = (cameraraw.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || len(m.Fields["exposureCompensation"]) != 0 || len(m.Fields["gpsLatitude"]) != 0 || len(m.Warnings) == 0 {
		t.Fatal(m, err)
	}
}

func TestDNGUserCommentAndXMP(t *testing.T) {
	const xmp = `<r:RDF xmlns:r="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><r:Description xmlns:e="http://ns.adobe.com/exif/1.0/" e:UserComment="other" xmlns:w="http://ns.adobe.com/xap/1.0/rights/" w:WebStatement="https://example.net"/></r:RDF>`
	const comment = "UNICODE\x00\xff\xfe\xfc\x00"
	b := make([]byte, 128)
	copy(b, "II*\x00\x08\x00\x00\x00")
	binary.LittleEndian.PutUint16(b[8:], 3)
	writeTag(b[10:], 50706, 1, 4, 0x401)
	writeTag(b[22:], 34665, 4, 1, 64)
	writeTag(b[34:], 700, 1, uint32(len(xmp)), 128)
	binary.LittleEndian.PutUint16(b[64:], 1)
	writeTag(b[66:], 0x9286, 7, uint32(len(comment)), 96)
	copy(b[96:], comment)
	a := cameraraw.Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(append(b, xmp...)))
	if err != nil {
		t.Fatal(err)
	}
	if s := m.SourcesFor(metadata.Comments); len(s) != 2 || !s[0].Selected || s[0].Values[0] != "ü" || s[0].Standard != "EXIF" || s[1].Standard != "XMP" ||
		len(m.Conflicts) != 1 || m.Conflicts[0] != metadata.Comments || m.Rights == nil || m.Rights.LicenseURL != "https://example.net" {
		t.Fatal(m.FieldSources, m.Conflicts)
	}
	caps := a.Capabilities()
	for _, f := range []metadata.Field{metadata.Comments, metadata.LicenseURL} {
		if !caps.Fields[f].Read || caps.Fields[f].Set || caps.FieldConstraints[f].Encoding == "ASCII" {
			t.Fatal(f, caps.Fields[f])
		}
	}
}
