package amigaicon

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"testing"
)

func smallClassicIcon() []byte {
	data := make([]byte, 100)
	binary.BigEndian.PutUint16(data[0:2], 0xe310)
	binary.BigEndian.PutUint16(data[2:4], 1)
	binary.BigEndian.PutUint16(data[12:14], 1)
	binary.BigEndian.PutUint16(data[14:16], 1)
	binary.BigEndian.PutUint32(data[22:26], 78)
	binary.BigEndian.PutUint16(data[82:84], 1) // image width
	binary.BigEndian.PutUint16(data[84:86], 1) // image height
	binary.BigEndian.PutUint16(data[86:88], 1) // depth
	binary.BigEndian.PutUint32(data[88:92], 98)
	data[92] = 1 // PlanePick
	data[98] = 0x80
	return data
}

func TestDecodeMemoryPointersNearIntegerBoundary(t *testing.T) {
	// DiskObject pointers can be original memory addresses. If they cannot
	// refer into this file, the serialized image/raster must be used instead.
	for _, tc := range []struct {
		name    string
		offset  int
		pointer uint32
	}{
		{"image memory pointer zero", 22, 0},
		{"raster memory pointer zero", 88, 0},
		{"image at EOF", 22, 100},
		{"raster one byte short", 88, 99},
		{"image near signed maximum", 22, 0x7ffffffc},
		{"raster near signed maximum", 88, 0x7fffffff},
		{"image high bit", 22, 0x80000000},
		{"raster high bit", 88, 0x80000000},
		{"image unsigned maximum", 22, 0xffffffff},
		{"raster unsigned maximum", 88, 0xffffffff},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := smallClassicIcon()
			binary.BigEndian.PutUint32(data[tc.offset:tc.offset+4], tc.pointer)
			decoded, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if got := color.NRGBAModel.Convert(decoded.Image.At(0, 0)); got != (color.NRGBA{A: 255}) {
				t.Fatalf("pixel=%v, want opaque black", got)
			}
		})
	}
}

func TestDecodeRejectsEveryTruncatedPrefix(t *testing.T) {
	data := smallClassicIcon()
	for size := 0; size < len(data); size++ {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			if img, err := (Decoder{}).Decode(data[:size]); err == nil || img != nil {
				t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
			}
		})
	}
}

func TestDecodeRejectsMalformedIconStructures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset int
		value  uint16
	}{
		{"bad magic", 0, 0},
		{"unsupported version", 2, 2},
		{"zero width", 82, 0},
		{"excessive width", 82, 513},
		{"zero height", 84, 0},
		{"excessive height", 84, 513},
		{"zero depth", 86, 0},
		{"excessive depth", 86, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := smallClassicIcon()
			binary.BigEndian.PutUint16(data[tc.offset:tc.offset+2], tc.value)
			if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
				t.Fatalf("Decode=(%v,%v), want nil image and error", img, err)
			}
		})
	}
}

func TestDecodeUsesSelectImageWhenNormalImageIsInvalid(t *testing.T) {
	data := smallClassicIcon()
	binary.BigEndian.PutUint32(data[22:26], 40) // in file, but no valid Image
	binary.BigEndian.PutUint32(data[26:30], 78)
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Meta["imageOffset"] != 78 {
		t.Fatalf("metadata=%v", decoded.Meta)
	}
	if got := color.NRGBAModel.Convert(decoded.Image.At(0, 0)); got != (color.NRGBA{A: 255}) {
		t.Fatalf("selected pixel=%v, want opaque black", got)
	}
}

func TestDecodeScansSerializedImageAfterUnusablePointers(t *testing.T) {
	for _, tc := range []struct {
		name             string
		normal, selected uint32
	}{
		{"null pointers", 0, 0},
		{"normal pointer addresses unrelated bytes", 40, 0},
		{"both pointers address unrelated bytes", 40, 42},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := smallClassicIcon()
			data := append([]byte(nil), original[:78]...)
			data = append(data, make([]byte, 32)...)
			data = append(data, original[78:]...)
			binary.BigEndian.PutUint32(data[22:26], tc.normal)
			binary.BigEndian.PutUint32(data[26:30], tc.selected)
			binary.BigEndian.PutUint32(data[120:124], 0x80000000) // serialized raster follows Image
			decoded, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if decoded.Meta["imageOffset"] != 110 {
				t.Fatalf("metadata=%v", decoded.Meta)
			}
			if got := color.NRGBAModel.Convert(decoded.Image.At(0, 0)); got != (color.NRGBA{A: 255}) {
				t.Fatalf("pixel=%v, want opaque black", got)
			}
		})
	}
}
