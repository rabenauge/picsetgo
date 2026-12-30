package all_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestMPOViews(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		data := testfixture.MPO(t, order)
		info, err := picsetgo.Identify(data)
		if err != nil || info.Format != "mpo" || info.Width != 2 {
			t.Fatalf("identify: %+v %v", info, err)
		}
		img, err := picsetgo.DecodeReader(bytes.NewReader(data))
		if err != nil || img.Format != "mpo" || img.Meta["pageCount"] != 2 || img.At(0, 0) != (color.Gray{Y: 32}) {
			t.Fatalf("first: %+v %v", img, err)
		}
		c, err := picsetgo.OpenCollectionBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if c.Len() != 2 || c.Entries()[1].Width != 3 || c.Entries()[1].Orientation != 6 || c.Entries()[1].SourceIndex != 1 {
			t.Fatalf("entries %+v", c.Entries())
		}
		if _, err := c.DecodeWithLimits(1, picsetgo.DecodeLimits{MaxDecodedBytes: 63}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Fatal(err)
		}
		second, err := c.DecodeOriented(1)
		if err != nil || second.Bounds().Dy() != 3 || second.At(0, 1) != (color.Gray{Y: 192}) {
			t.Fatalf("second %+v %v", second, err)
		}
		m, err := decoded.FromImage(second)
		if err != nil || m.Format != "mpo" || m.PageCount != 2 || m.PageIndex == nil || *m.PageIndex != 1 {
			t.Fatal(m, err)
		}
	}
}

func TestMPOMetadata(t *testing.T) {
	data := testfixture.MPO(t, binary.BigEndian)
	key, err := all.Detect(t.Context(), bytes.NewReader(data), int64(len(data)))
	if err != nil || key != "mpo" {
		t.Fatalf("key %q %v", key, err)
	}
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for i, comment := range []string{"first", "second"} {
		m, err := c.Metadata(i)
		if err != nil || m.Format != "mpo" || m.PageIndex == nil || *m.PageIndex != i || m.PageCount != 2 || m.Width != 2+i || len(m.Fields[metadata.Comments]) != 1 || m.Fields[metadata.Comments][0] != comment || m.Technical.FileSize != int64(len(data)) {
			t.Fatalf("entry %d: %+v %v", i, m, err)
		}
	}
	var updated bytes.Buffer
	if err := c.UpdateMetadata(1, &updated, metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"x"}}}); err != nil {
		t.Fatal(err)
	}
	copy, err := picsetgo.OpenCollectionBytes(updated.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	for i := range 2 {
		m, err := copy.Metadata(i)
		if err != nil || len(m.Fields[metadata.Title]) != i {
			t.Fatalf("view %d: %+v %v", i, m, err)
		}
		if _, err := copy.Decode(i); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMPOInvalidIndex(t *testing.T) {
	for _, at := range []int{40, 64, 80, 84} {
		data := testfixture.MPO(t, binary.BigEndian)
		binary.BigEndian.PutUint32(data[at:], 0xffffffff)
		if _, err := picsetgo.OpenCollectionBytes(data); err == nil {
			t.Errorf("accepted corrupt index at %d", at)
		}
	}
}

func TestMPOViewAttributes(t *testing.T) {
	data := testfixture.MPO(t, binary.BigEndian)
	// Secondary JPEG with its own MP Attribute IFD, four tags and two rationals.
	attr := make([]byte, 78)
	copy(attr, "II*\x00")
	le := binary.LittleEndian
	le.PutUint32(attr[4:], 8)
	le.PutUint16(attr[8:], 4)
	for i, tag := range []uint16{0xb101, 0xb204, 0xb205, 0xb206} {
		row := attr[10+i*12:]
		le.PutUint16(row, tag)
		le.PutUint16(row[2:], []uint16{4, 4, 10, 5}[i])
		le.PutUint32(row[4:], 1)
		le.PutUint32(row[8:], []uint32{2, 1, 62, 70}[i])
	}
	le.PutUint32(attr[62:], 0xfffffffd)
	le.PutUint32(attr[66:], 2)
	le.PutUint32(attr[70:], 65)
	le.PutUint32(attr[74:], 1)
	segment := append([]byte("\xff\xe2\x00\x54MPF\x00"), attr...)
	pos := int(binary.BigEndian.Uint32(data[84:])) + 10 + 2
	data = append(append(bytes.Clone(data[:pos]), segment...), data[pos:]...)
	binary.BigEndian.PutUint32(data[80:], uint32(len(data)-pos+2))
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m, err := c.Metadata(1)
	if err != nil {
		t.Fatal(err)
	}
	img, err := c.Decode(1)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := decoded.FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, mp := range []*metadata.MPImage{m.MPF, dec.MPF} {
		b, err := json.Marshal(mp)
		if err != nil {
			t.Fatal(err)
		}
		var values map[string]any
		if err := json.Unmarshal(b, &values); err != nil {
			t.Fatal(err)
		}
		if values["individualImageNumber"] != 2.0 || values["baseViewpointNumber"] != 1.0 || values["convergenceAngle"] != -1.5 || values["baselineLength"] != 65.0 {
			t.Errorf("%s", b)
		}
	}
}

func TestMPFSecondaryGainMapKeepsJPEGKey(t *testing.T) {
	data := testfixture.MPO(t, binary.BigEndian)
	// Some MPF gain maps only carry parameters in the secondary JPEG.
	xmp := "http://ns.adobe.com/xap/1.0/\x00" + `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:g="http://ns.adobe.com/hdr-gain-map/1.0/" g:Version="1.0" g:GainMapMax="2" g:HDRCapacityMax="2"/></rdf:RDF>`
	segment := append(binary.BigEndian.AppendUint16([]byte{255, 225}, uint16(len(xmp)+2)), xmp...)
	pos := int(binary.BigEndian.Uint32(data[84:])) + 10 + 2
	data = append(append(bytes.Clone(data[:pos]), segment...), data[pos:]...)
	binary.BigEndian.PutUint32(data[80:], uint32(len(data)-pos+2))
	binary.BigEndian.PutUint32(data[64:], 0)
	img, err := picsetgo.DecodeBySignature(data)
	if err != nil || img.Format != "jpeg" || img.Meta["gainMap"] == nil {
		t.Fatalf("gain image %+v %v", img, err)
	}
}
