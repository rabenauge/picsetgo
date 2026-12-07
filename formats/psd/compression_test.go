package psd

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func compressionHex(t *testing.T, s string) []byte {
	t.Helper()
	v, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// Original 3x2, two-channel samples. The compressed reference vectors were
// generated and independently decoded with psd-tools 1.10.13 compression.compress
// and compression.decompress using ZIP_WITH_PREDICTION, width=3, height=4.
// The floating-point vector includes infinities, a NaN payload and signed zero.
func TestPredictionReference(t *testing.T) {
	for _, tc := range []struct {
		depth           int
		raw, compressed string
	}{
		{8, "11132b599df767ed893b03e1", "789c1364928874894a6f9b637de21e00142c048d"},
		{16, "11132b599df767ed893b03e1d5dfff3581e35be98d4717fd", "789c131496722b9a97fe56d1af6ad9d5fb9a614deba25f1ac6756d030078120aee"},
		{32, "c02000003f8000007fc00034000000017f800000ff8000004000000012345678ffff000000000000800000003eaaaaab", "789c3b50efb030c1c18101084c18ea1b181b181a181818ff33385c7acb68729a316c1543450743c3be430cabc240683500692f0fe0"},
	} {
		h := header{width: 3, height: 2, channels: 2, depth: tc.depth, version: 1}
		raw, packed := compressionHex(t, tc.raw), compressionHex(t, tc.compressed)
		for _, keep := range []int{1, 2} {
			p, err := readPlanes(bytes.NewReader(packed), h, 3, keep)
			if err != nil || len(p) != keep || !bytes.Equal(bytes.Join(p, nil), raw[:len(raw)/2*keep]) {
				t.Fatalf("depth %d keep %d: planes=%x error=%v", tc.depth, keep, p, err)
			}
		}
	}
}

func zipPart(b []byte) []byte {
	var buf bytes.Buffer
	z := zlib.NewWriter(&buf)
	_, _ = z.Write(b)
	_ = z.Close()
	return buf.Bytes()
}

func TestCompositeZIPStreams(t *testing.T) {
	h := header{width: 3, height: 2, channels: 2, depth: 8, version: 1}
	raw := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	for _, encoded := range [][]byte{zipPart(raw), append(zipPart(raw[:6]), zipPart(raw[6:])...)} {
		p, err := readPlanes(bytes.NewBuffer(encoded), h, 2, 2)
		if err != nil || !bytes.Equal(bytes.Join(p, nil), raw) {
			t.Fatalf("planes=%x error=%v", p, err)
		}
	}
	corrupt := zipPart(raw)
	corrupt[len(corrupt)-1] ^= 0x80
	for name, encoded := range map[string][]byte{
		"short": zipPart(raw[:11]), "long": zipPart(append(raw, 1)), "checksum": corrupt,
		"missing trailer":    zipPart(raw)[:len(zipPart(raw))-1],
		"split inside plane": append(zipPart(raw[:3]), zipPart(raw[3:])...),
		"extra member":       append(zipPart(raw), zipPart(nil)...),
		"empty first member": append(zipPart(nil), zipPart(raw)...),
	} {
		if _, err := readPlanes(bytes.NewReader(encoded), h, 2, 1); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestRLECompressedRowBoundaries(t *testing.T) {
	for _, version := range []int{1, 2} {
		h := header{width: 3, height: 1, depth: 8, channels: 2, version: version}
		// Arbitrarily many legal no-op commands may follow the decoded pixels.
		row1 := append([]byte{0xff, 19, 0, 23}, bytes.Repeat([]byte{0x80}, 9000)...)
		row2 := []byte{0x80, 2, 9, 7, 3}
		for name, row := range map[string][]byte{"valid": row2, "short literal": {2, 1, 2}, "short repeat": {0xfe}, "excess output": {0xfd, 3}, "short output": {0x80}, "trailing packet": {0xfe, 3, 0xfe, 4}} {
			var encoded []byte
			for _, n := range []int{len(row1), len(row)} {
				if version == 2 {
					encoded = binary.BigEndian.AppendUint32(encoded, uint32(n))
				} else {
					encoded = binary.BigEndian.AppendUint16(encoded, uint16(n))
				}
			}
			encoded = append(encoded, row1...)
			encoded = append(encoded, row...)
			p, err := readPlanes(bytes.NewReader(encoded), h, 1, 1)
			if name == "valid" {
				if err != nil || len(p) != 1 || !bytes.Equal(p[0], []byte{19, 19, 23}) {
					t.Fatalf("version=%d planes=%x error=%v", version, p, err)
				}
			} else if err == nil {
				t.Errorf("version=%d accepted malformed discarded channel (%s)", version, name)
			}
		}
	}
}

func TestBitmapRowSizeAndUnsupportedPrediction(t *testing.T) {
	h := header{version: 1, width: 9, height: 2, channels: 1, depth: 1}
	raw := []byte{0xa5, 0x80, 0x55, 0}
	rle := append([]byte{0, 3, 0, 3, 1}, raw[:2]...)
	rle = append(rle, 1, raw[2], raw[3])
	for compression, encoded := range [][]byte{raw, rle, zipPart(raw)} {
		p, err := readPlanes(bytes.NewReader(encoded), h, compression, 1)
		if err != nil || len(p) != 1 || !bytes.Equal(p[0], raw) {
			t.Fatalf("compression=%d planes=%x error=%v", compression, p, err)
		}
		if _, err := readPlanes(bytes.NewReader(encoded[:len(encoded)-1]), h, compression, 1); err == nil {
			t.Fatalf("accepted truncated bitmap, compression %d", compression)
		}
	}
	if _, err := readPlanes(bytes.NewReader(zipPart(raw)), h, 3, 1); err == nil {
		t.Fatal("accepted prediction for a packed bitmap")
	}
}

func FuzzCompositeCompression(f *testing.F) {
	f.Add(byte(0), byte(0), []byte{0xa0})
	f.Add(byte(1), byte(1), []byte{0, 2, 0xfe, 100})
	f.Add(byte(2), byte(2), zipPart([]byte{1, 2, 3, 4, 5, 6}))
	f.Add(byte(3), byte(3), zipPart([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}))
	f.Fuzz(func(t *testing.T, c, depth byte, payload []byte) {
		h := header{version: 1, width: 3, height: 1, channels: 1, depth: []int{1, 8, 16, 32}[depth%4]}
		p, err := readPlanes(bytes.NewReader(payload), h, int(c%4), 1)
		if err == nil && (len(p) != 1 || len(p[0]) != (h.width*h.depth+7)/8) {
			t.Fatalf("incorrect output size: %x", p)
		}
	})
}

func BenchmarkCompositeDecompression(b *testing.B) {
	for _, spec := range []struct {
		name                       string
		version, size, depth, comp int
	}{
		{"small-raw", 1, 16, 8, 0}, {"large-raw", 1, 1024, 8, 0}, {"psb-rle", 2, 1024, 8, 1},
		{"zip16", 1, 1024, 16, 2}, {"prediction8", 1, 1024, 8, 3}, {"prediction16", 1, 1024, 16, 3}, {"prediction32", 2, 1024, 32, 3},
	} {
		b.Run(spec.name, func(b *testing.B) {
			h := header{version: spec.version, width: spec.size, height: spec.size, channels: 3, depth: spec.depth}
			rowBytes := spec.size * spec.depth / 8
			size := rowBytes * h.channels * h.height
			var data []byte
			switch spec.comp {
			case 0:
				data = make([]byte, size)
			case 1:
				for range h.height * h.channels {
					data = binary.BigEndian.AppendUint32(data, uint32(rowBytes/128*2))
				}
				data = append(data, bytes.Repeat([]byte{0x81, 0}, size/128)...)
			default:
				data = zipPart(make([]byte, size))
			}
			b.ReportAllocs()
			b.SetBytes(int64(size))
			b.ResetTimer()
			b.ReportMetric(float64(len(data)), "input-B/op")
			for range b.N {
				if _, err := readPlanes(bytes.NewReader(data), h, spec.comp, h.channels); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
