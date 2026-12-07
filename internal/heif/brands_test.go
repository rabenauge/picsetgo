package heif

import (
	"encoding/binary"
	"testing"
)

func ftyp(major string, compatible ...string) []byte {
	data := make([]byte, 16+4*len(compatible))
	binary.BigEndian.PutUint32(data, uint32(len(data)))
	copy(data[4:8], "ftyp")
	copy(data[8:12], major)
	for i, brand := range compatible {
		copy(data[16+4*i:], brand)
	}
	return data
}

func TestDetectBrands(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"heic", ftyp("heic", "mif1"), "heic"},
		{"heix", ftyp("heix"), "heic"},
		{"hevc", ftyp("hevc"), "heic"},
		{"hevx", ftyp("hevx"), "heic"},
		{"heic compatible", ftyp("mif1", "heix"), "heic"},
		{"avif", ftyp("avif", "mif1"), "avif"},
		{"avif sequence", ftyp("avis", "msf1"), "avif"},
		{"avif compatible", ftyp("mif1", "avif"), "avif"},
		{"avif wins", ftyp("heic", "avif"), "avif"},
		{"generic HEIF", ftyp("mif1", "msf1"), ""},
		{"mp4", ftyp("isom", "mp41"), ""},
		{"jpeg2000 HEIF", ftyp("mif1", "j2ki"), ""},
		{"brand beyond ftyp", append(ftyp("mif1"), []byte("avif")...), ""},
		{"empty", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Detect(tc.data); got != tc.want {
				t.Fatalf("Detect=%q, want %q", got, tc.want)
			}
		})
	}
}

func TestDetectExtendedAndZeroSizes(t *testing.T) {
	base := ftyp("mif1", "avif")
	extended := make([]byte, len(base)+8)
	binary.BigEndian.PutUint32(extended, 1)
	copy(extended[4:8], "ftyp")
	binary.BigEndian.PutUint64(extended[8:16], uint64(len(extended)))
	copy(extended[16:], base[8:])
	if got := Detect(extended); got != "avif" {
		t.Fatalf("extended ftyp=%q", got)
	}
	binary.BigEndian.PutUint32(base, 0) // Box extends to EOF.
	if got := Detect(base); got != "avif" {
		t.Fatalf("zero-sized ftyp=%q", got)
	}
}

func TestDetectDamagedBrandHeaders(t *testing.T) {
	// A present major brand still identifies a damaged file, so the registry
	// reports a recognized error instead of handing it to a raw-screen decoder.
	data := ftyp("avif", "mif1")
	for _, size := range []uint32{8, 15, 17, 0xffffffff} {
		binary.BigEndian.PutUint32(data, size)
		if got := Detect(data); got != "avif" {
			t.Fatalf("size=%d: Detect=%q", size, got)
		}
	}
	for n := 0; n < 12; n++ {
		if got := Detect(data[:n]); got != "" {
			t.Fatalf("prefix %d=%q", n, got)
		}
	}
	// Minor version and incomplete compatible brands are never signatures.
	data = ftyp("mif1")
	copy(data[12:16], "avif")
	if got := Detect(data); got != "" {
		t.Fatalf("minor version interpreted as brand: %q", got)
	}
	data = append(ftyp("mif1"), []byte("avi")...)
	binary.BigEndian.PutUint32(data, uint32(len(data)))
	if got := Detect(data); got != "" {
		t.Fatalf("partial brand=%q", got)
	}
}

func FuzzDetect(f *testing.F) {
	f.Add(ftyp("heic", "mif1"))
	f.Add(ftyp("avif", "mif1"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		got := Detect(data)
		if got != "" && got != "heic" && got != "avif" {
			t.Fatalf("unexpected format %q", got)
		}
	})
}
