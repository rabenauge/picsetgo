package main

import (
	"bytes"
	"encoding/csv"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestParseResult(t *testing.T) {
	ref := reference{width: 2, height: 1, pixels: []byte{0, 0, 0, 255, 0, 0, 0, 255}}
	for _, tt := range []struct{ line, status string }{
		{"ok 2 1 101 VipsForeignLoadPngBuffer 000000ff000000ff", "ok"},
		{"ok 2 1 101 PNG 050505ff050505ff", "ok"},
		{"ok 2 1 101 PNG 060606ff060606ff", "pixels"},
		{"ok 2 1 101 PNG 000000f6000000ff", "pixels"},
		{"ok 1 2 101 PNG 000000ff000000ff", "dimensions"},
		{"multi", "multi"},
		{"decode", "decode"},
	} {
		got, err := parseResult("vips", tt.line, ref)
		if err != nil || got.status != tt.status {
			t.Errorf("%s: got %+v, %v, want %s", tt.line, got, err, tt.status)
		}
		if strings.Contains(tt.line, "PngBuffer") && (got.loader != "PngBuffer" || got.ns != 101 || got.mae != "0.000") {
			t.Errorf("incorrect timing or loader: %+v", got)
		}
	}
	for _, line := range []string{"", "ok 2 1 101 PNG 00", "ok 2 1 0 PNG 000000ff000000ff", "unexpected"} {
		if _, err := parseResult("qt", line, ref); err == nil {
			t.Errorf("accepted malformed reply %q", line)
		}
	}
}

func TestRejectLocalizedColorMismatch(t *testing.T) {
	ref := reference{width: 16, height: 16, pixels: make([]byte, 1024)}
	line := "ok 16 16 42 PNG 41" + strings.Repeat("00", 1023)
	if got, err := parseResult("magick", line, ref); err != nil || got.status != "pixels" {
		t.Errorf("single large difference: %+v, %v", got, err)
	}
}

func TestMemoryRow(t *testing.T) {
	var src bytes.Buffer
	if err := png.Encode(&src, image.NewGray(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	out := csv.NewWriter(&dst)
	out.Comma = '\t'
	b := benchmark{runs: 3, memory: true, out: out, counts: map[string]int{}}
	if err := b.measure("corpus", src.Bytes()); err != nil {
		t.Fatal(err)
	}
	out.Flush()
	fields := strings.Split(strings.TrimSpace(dst.String()), "\t")
	if len(fields) != 9 || fields[1] != "png" || fields[4] != "3" || fields[5] != "2" || fields[7] == "0" || fields[8] == "0" || b.counts["png"] != 1 {
		t.Fatalf("unexpected row %q", dst.String())
	}
}

func TestPeakStatus(t *testing.T) {
	n, err := highWaterKiB("Name:\tdriver\nVmHWM:\t  24088 kB\nVmRSS:\t1000 kB\n")
	if err != nil || n != 24088 {
		t.Fatalf("VmHWM = %d, %v", n, err)
	}
	for _, bad := range []string{"VmRSS: 800 kB", "VmHWM: 800 MB", "VmHWM: 0 kB", "VmHWM: broken kB"} {
		if _, err := highWaterKiB(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
