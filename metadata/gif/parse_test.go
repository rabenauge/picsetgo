package gif

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

const (
	scanHeader = "GIF87a\x03\x00\x02\x00\x00\x00\x00"
	scanImage  = "\x2c\x00\x00\x00\x00\x03\x00\x02\x00\x00"
)

func TestParseFollowsBlockBoundaries(t *testing.T) {
	first := "\x21\xfe\x02ab\x02cd\x00"
	empty := "\x21\xfe\x00"
	// Delimiters in opaque data, color tables, and trailing bytes are payload.
	palette := "\x21\xfe\x00\x3b\x2c\x00"
	header := "GIF89a\x03\x00\x02\x00\x80\x00\x00" + palette
	middle := "\x21\x01\x0c\x00\x00\x00\x00\x03\x00\x02\x00\x01\x01\x00\x01\x03\x21\xfe\x00\x00" +
		"\x21\xff\x0bNETSCAPE2.0\x03\x01\x00\x00\x00" +
		"\x21\xd0\x03\x21\xfe\x00\x01\x3b\x00" +
		"\x21\xf9\x04\x00\x00\x00\x00\x00" +
		scanImage[:9] + "\x80" + palette + "\x02\x04\x00\x21\xfe\x3b\x00"
	src := []byte(header + first + middle + empty + "\x3b" + first)
	doc, err := parse(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if doc.width != 3 || doc.height != 2 || doc.version != "GIF89a" ||
		doc.headerEnd != len(header) || len(doc.comments) != 2 {
		t.Fatalf("unexpected document %+v", doc)
	}
	for i, want := range []struct{ raw, payload string }{{first, "abcd"}, {empty, ""}} {
		c := doc.comments[i]
		if string(src[c.start:c.end]) != want.raw || string(c.data) != want.payload {
			t.Errorf("comment %d has bytes %x and payload %x", i, src[c.start:c.end], c.data)
		}
	}
	for i := 0; i <= len(header+first+middle+empty); i++ {
		if _, err := parse(context.Background(), src[:i]); err == nil {
			t.Fatalf("accepted truncation at byte %d", i)
		}
	}
}

func TestParseAcceptsGIF87aWithNoPalette(t *testing.T) {
	for _, blocks := range []string{"", "\x21\xfe\x01c\x00", scanImage + "\x02\x02\x44\x01\x00"} {
		doc, err := parse(context.Background(), []byte(scanHeader+blocks+"\x3b"))
		if err != nil || doc.version != "GIF87a" {
			t.Fatalf("blocks %x: doc=%+v err=%v", blocks, doc, err)
		}
	}
}

func TestParseRejectsInvalidFraming(t *testing.T) {
	for name, blocks := range map[string]string{
		"unknown introducer":       "\xaa",
		"comment length":           "\x21\xfe\xff",
		"control length":           "\x21\xf9\x03\x00\x00\x00\x00",
		"control terminator":       "\x21\xf9\x04\x00\x00\x00\x00\x01z\x00",
		"application length":       "\x21\xff\x03abc\x00",
		"text length":              "\x21\x01\x03abc\x00",
		"zero image width":         "\x2c\x00\x00\x00\x00\x00\x00\x02\x00\x00\x02\x01a\x00",
		"zero image height":        "\x2c\x00\x00\x00\x00\x03\x00\x00\x00\x00\x02\x01a\x00",
		"image beyond right edge":  "\x2c\x01\x00\x00\x00\x03\x00\x02\x00\x00\x02\x01a\x00",
		"image beyond bottom edge": "\x2c\x00\x00\x01\x00\x03\x00\x02\x00\x00\x02\x01a\x00",
		"small code size":          scanImage + "\x01\x01a\x00",
		"large code size":          scanImage + "\x09\x01a\x00",
		"empty image data":         scanImage + "\x02\x00",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parse(context.Background(), []byte(scanHeader+blocks+"\x3b")); err == nil {
				t.Fatal("accepted invalid GIF")
			}
		})
	}
	for _, header := range []string{"GIF90a" + scanHeader[6:], scanHeader[:6] + "\x00\x00" + scanHeader[8:], scanHeader[:8] + "\x00\x00" + scanHeader[10:]} {
		if _, err := parse(context.Background(), []byte(header+"\x3b")); err == nil {
			t.Errorf("accepted header %x", header)
		}
	}
}

func TestParseLimitsApplyOnlyToComments(t *testing.T) {
	big := bytes.Repeat(append([]byte{255}, make([]byte, 255)...), (16<<20)/255+1)
	for _, tc := range []struct {
		label   byte
		wantErr bool
	}{{0xd0, false}, {0xfe, true}} {
		src := append([]byte(scanHeader), 0x21, tc.label)
		src = append(src, big...)
		src = append(src, 0, 0x3b)
		if _, err := parse(context.Background(), src); (err != nil) != tc.wantErr {
			t.Errorf("label %x: err=%v", tc.label, err)
		}
	}
	src := append([]byte(scanHeader), bytes.Repeat([]byte{0x21, 0xfe, 0}, (16<<10)+1)...)
	if _, err := parse(context.Background(), append(src, 0x3b)); err == nil {
		t.Fatal("accepted too many empty comments")
	}
}

func TestParseHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := parse(ctx, []byte(scanHeader+"\x3b")); !errors.Is(err, context.Canceled) {
		t.Fatalf("error %v", err)
	}
}

func TestTenByteApplicationHeader(t *testing.T) {
	data := []byte(scanHeader + "!\xff\x0a1234567890\x01z\x00!\xfe\x01x\x00;")
	d, err := parse(t.Context(), data)
	if err != nil || len(d.comments) != 1 || string(d.comments[0].data) != "x" {
		t.Fatal(d, err)
	}
}
