package all_test

import (
	"bytes"
	"image/color"
	"os"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

// libtiff fixture with three independently Deflate-compressed tiled pages.
func TestBigTIFFPageMetadata(t *testing.T) {
	b, err := os.ReadFile("../../metadata/tiff/testdata/big-be.tif")
	if err != nil {
		t.Fatal(err)
	}
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Len() != 3 {
		t.Fatal(c.Entries())
	}
	m, err := c.Metadata(1)
	if err != nil || m.Variant != "BigTIFF" || m.PageCount != 3 || m.PageIndex == nil || *m.PageIndex != 1 ||
		!reflect.DeepEqual(m.Fields[metadata.Description], []string{"caption 1"}) {
		t.Fatal(m, err)
	}
	var dst bytes.Buffer
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Köln"}}}
	if err := c.UpdateMetadata(1, &dst, patch); err != nil {
		t.Fatal(err)
	}
	edited, err := picsetgo.OpenCollectionBytes(dst.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	defer edited.Close()
	for i, info := range c.Entries() {
		if info.Kind != picsetgo.EntryPage || info.Format != "tiff" || info.Width != 19+i || info.Height != 7+i {
			t.Fatal(info)
		}
		img, err := c.Decode(i)
		if err != nil || img.At(17, 1) != (color.Gray{Y: byte(33 + i)}) {
			t.Fatal(img, err)
		}
		snapshot, err := decoded.FromImage(img)
		if err != nil || snapshot.Variant != "BigTIFF" || snapshot.PageCount != 3 || snapshot.PageIndex == nil || *snapshot.PageIndex != i || snapshot.Technical.ByteOrder != "big" {
			t.Fatal(snapshot, err)
		}
		after, err := edited.Decode(i)
		if err != nil || !reflect.DeepEqual(img, after) {
			t.Fatalf("page %d changed: %v", i, err)
		}
		m, err := edited.Metadata(i)
		if err != nil || (i == 1) != reflect.DeepEqual(m.Fields[metadata.Title], patch[0].Values) {
			t.Fatal(m, err)
		}
	}
}
