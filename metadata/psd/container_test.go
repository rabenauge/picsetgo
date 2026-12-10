package psd

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"testing"
)

func containerFixture(version uint16, resources, composite []byte) []byte {
	header := make([]byte, 26)
	copy(header, "8BPS")
	be := binary.BigEndian
	be.PutUint16(header[4:], version)
	be.PutUint16(header[12:], 1)
	be.PutUint32(header[14:], 1)
	be.PutUint32(header[18:], 3)
	be.PutUint16(header[22:], 8)
	be.PutUint16(header[24:], 8) // Duotone, with opaque color mode data.
	b := be.AppendUint32(header, 2)
	b = append(b, 23, 15)
	b = be.AppendUint32(b, uint32(len(resources)))
	b = append(b, resources...)
	if version == 2 {
		b = be.AppendUint64(b, 12)
	} else {
		b = be.AppendUint32(b, 12)
	}
	b = append(b, make([]byte, 12)...)
	return append(b, composite...)
}

func TestContainerResourceRewritePreservesSurroundingBytes(t *testing.T) {
	// Both Pascal-name and payload pad bytes are intentionally nonzero.
	const private = "MeSa\x04\x24\x02xy\xff\x00\x00\x00\x01P\xaa"
	const xmp = "8BIM\x04\x24\x02xy\xfe\x00\x00\x00\x01X\xbb"
	const other = "8BIM\xab\xcd\x00\x12\x00\x00\x00\x01O\xcc"
	const changed = "8BIM\x04\x24\x02xy\xfe\x00\x00\x00\x03new\xbb"
	const inserted = "8BIM\x04\x04\x00\x00\x00\x00\x00\x01I\x00"
	for _, version := range []uint16{1, 2} {
		for _, compression := range []uint16{0, 1, 2, 3} {
			composite := binary.BigEndian.AppendUint16(nil, compression)
			switch compression {
			case 0:
				composite = append(composite, 19, 20, 21)
			case 1:
				if version == 2 {
					composite = append(composite, 0, 0)
				}
				composite = append(composite, 0, 4, 2, 19, 20, 21)
			default:
				composite = append(composite, []byte{0x78, 0x9c, 0x13, 0x16, 0x11, 0x05, 0, 0, 0x79, 0, 0x3d}...)
			}
			raw := containerFixture(version, []byte(private+xmp+other), composite)
			d, err := parseDocument(t.Context(), raw)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := d.rewrite(t.Context(), &out, map[uint16][]byte{1060: []byte("new"), 1028: []byte("I")}); err != nil {
				t.Fatal(err)
			}
			want := containerFixture(version, []byte(private+changed+other+inserted), composite)
			if !bytes.Equal(out.Bytes(), want) {
				t.Fatalf("version %d compression %d\ngot  %x\nwant %x", version, compression, out.Bytes(), want)
			}
		}
	}
}

func TestContainerReferenceFiles(t *testing.T) {
	for _, variant := range []string{"PSD", "PSB"} {
		raw, err := os.ReadFile("../../testimgs/psd/swatches." + strings.ToLower(variant))
		if err != nil {
			t.Fatal(err)
		}
		d, err := parseDocument(t.Context(), raw)
		if err != nil {
			t.Fatal(err)
		}
		if d.variant != variant || d.width != 3 || d.height != 2 {
			t.Fatalf("got %s %dx%d", d.variant, d.width, d.height)
		}
		var out bytes.Buffer
		if err := d.rewrite(t.Context(), &out, nil); err != nil || !bytes.Equal(out.Bytes(), raw) {
			t.Fatalf("%s identity rewrite: %v, equal %t", variant, err, bytes.Equal(out.Bytes(), raw))
		}
	}
}

func TestContainerRejectsInvalidExtents(t *testing.T) {
	valid := func() []byte { return containerFixture(2, nil, []byte{0, 0, 1, 2, 3}) }
	for name, offset := range map[string]int{"signature": 0, "version": 4, "reserved": 7, "channels": 12, "width": 18, "depth": 22, "mode": 24, "color length": 26, "resource length": 32, "wide layer length": 36} {
		t.Run(name, func(t *testing.T) {
			raw := valid()
			raw[offset] = 0xff
			if _, err := parseDocument(t.Context(), raw); err == nil {
				t.Fatal("accepted invalid field")
			}
		})
	}
	for name, composite := range map[string][]byte{"missing compression": {0}, "unknown": {0, 7, 0}, "raw short": {0, 0, 1, 2}, "raw extra": {0, 0, 1, 2, 3, 4}, "RLE table short": {0, 1, 0, 0}, "RLE data short": {0, 1, 0, 0, 0, 3, 1, 2}, "RLE data extra": {0, 1, 0, 0, 0, 1, 1, 2}, "ZIP empty": {0, 2}} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseDocument(t.Context(), containerFixture(2, nil, composite)); err == nil {
				t.Fatal("accepted invalid composite")
			}
		})
	}
	for _, bad := range []string{"8BIM\x00\x01\x08short", "8BIM\x00\x01\x00\x00\xff\xff\xff\xff", "8BIM\x00\x01\x00\x00\x00\x00\x00\x01X"} {
		if _, err := parseDocument(t.Context(), containerFixture(1, []byte(bad), []byte{0, 0, 1, 2, 3})); err == nil {
			t.Fatal("accepted partial resource")
		}
	}
}

func TestContainerRejectsTooManyResourcesBeforeWriting(t *testing.T) {
	const empty = "8BIM\x00\x01\x00\x00\x00\x00\x00\x00"
	blocks := bytes.Repeat([]byte(empty), 65536)
	raw := containerFixture(1, blocks, []byte{0, 0, 1, 2, 3})
	d, err := parseDocument(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := d.rewrite(t.Context(), &out, map[uint16][]byte{1060: []byte("x")}); err == nil || out.Len() != 0 {
		t.Fatalf("count limit: wrote %d bytes, error %v", out.Len(), err)
	}
	// A repeated edit can expand a small input beyond the full file limit.
	if err := d.rewrite(t.Context(), &out, map[uint16][]byte{1: make([]byte, 8192)}); err == nil || out.Len() != 0 {
		t.Fatalf("size limit: wrote %d bytes, error %v", out.Len(), err)
	}
	if _, err := parseDocument(t.Context(), containerFixture(1, append(blocks, empty...), []byte{0, 0, 1, 2, 3})); err == nil {
		t.Fatal("accepted excess resources")
	}
}

func TestContainerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	raw := containerFixture(1, nil, []byte{0, 0, 1, 2, 3})
	if _, err := parseDocument(ctx, raw); !errors.Is(err, context.Canceled) {
		t.Fatalf("parse returned %v", err)
	}
	d, err := parseDocument(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := d.rewrite(ctx, &out, nil); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("wrote %d bytes, error %v", out.Len(), err)
	}
}

func TestContainerDeclaredMissingComposite(t *testing.T) {
	// VersionInfo v1, no merged data, writer "W", reader "R", file version 1.
	const declaration = "\x00\x00\x00\x01\x00\x00\x00\x00\x01\x00W\x00\x00\x00\x01\x00R\x00\x00\x00\x01"
	makeBlock := func(sig, payload string) []byte {
		b := append([]byte(sig), 4, 33, 0, 0)
		b = binary.BigEndian.AppendUint32(b, uint32(len(payload)))
		b = append(b, payload...)
		if len(payload)%2 == 1 {
			b = append(b, 0)
		}
		return b
	}
	for _, version := range []uint16{1, 2} {
		block := makeBlock("8BIM", declaration)
		for _, tail := range [][]byte{nil, []byte("placeholder preview")} {
			d, err := parseDocument(t.Context(), containerFixture(version, block, tail))
			if err != nil {
				t.Fatalf("version %d: %v", version, err)
			}
			var dst bytes.Buffer
			if err := d.rewrite(t.Context(), &dst, map[uint16][]byte{1060: []byte("x")}); err != nil {
				t.Fatal(err)
			}
			const newResource = "8BIM\x04\x24\x00\x00\x00\x00\x00\x01x\x00"
			if want := containerFixture(version, append(bytes.Clone(block), newResource...), tail); !bytes.Equal(dst.Bytes(), want) {
				t.Fatal("rewrite changed original sections or the placeholder")
			}
		}
		for name, block := range map[string][]byte{
			"private":           makeBlock("MeSa", declaration),
			"unknown version":   makeBlock("8BIM", "\x00\x00\x00\x02"+declaration[4:]),
			"composite present": makeBlock("8BIM", declaration[:4]+"\x01"+declaration[5:]),
		} {
			if _, err := parseDocument(t.Context(), containerFixture(version, block, nil)); err == nil {
				t.Errorf("%s bypassed composite check", name)
			}
		}
		for name, payload := range map[string]string{
			"flag":         declaration[:4] + "\x02" + declaration[5:],
			"writer":       declaration[:5] + "\xff\xff\xff\xff" + declaration[9:],
			"reader":       declaration[:11] + "\xff\xff\xff\xff" + declaration[15:],
			"file version": declaration[:len(declaration)-1],
		} {
			if _, err := parseDocument(t.Context(), containerFixture(version, makeBlock("8BIM", payload), []byte{0, 0, 1, 2, 3})); err == nil {
				t.Errorf("accepted invalid VersionInfo %s", name)
			}
		}
	}
}
