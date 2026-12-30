package pngimage

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"math/rand/v2"
	"testing"
)

func rgbFixture(t *testing.T, first byte, adjust int, corrupt bool) []byte {
	t.Helper()
	const w, h = 259, 257
	var result bytes.Buffer
	result.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(name string, p []byte) {
		result.Write(binary.BigEndian.AppendUint32(nil, uint32(len(p))))
		start := result.Len()
		result.WriteString(name)
		result.Write(p)
		result.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(result.Bytes()[start:])))
	}
	header := binary.BigEndian.AppendUint32(nil, w)
	header = binary.BigEndian.AppendUint32(header, h)
	chunk("IHDR", append(header, 8, 2, 0, 0, 0))
	b := make([]byte, h*(1+w*3)+adjust)
	rand.NewChaCha8([32]byte{2}).Read(b)
	for i := range h {
		b[i*(1+w*3)] = (byte(i) + first) % 5
	}
	b[0] = first
	var compressed bytes.Buffer
	z := zlib.NewWriter(&compressed)
	if _, err := z.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	p := compressed.Bytes()
	if corrupt {
		p[len(p)-1] ^= 1
	}
	// Split the zlib header, flate blocks and final checksum.
	for _, n := range []int{1, 79, 8193, len(p) - 1 - 79 - 8193 - 2, 2} {
		chunk("IDAT", p[:n])
		p = p[n:]
	}
	chunk("IEND", nil)
	return result.Bytes()
}

func TestRGBFilters(t *testing.T) {
	for first := range byte(5) {
		data := rgbFixture(t, first, 0, false)
		want, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeRGB(data)
		if got == nil || err != nil {
			t.Fatalf("filter %d: %v", first, err)
		}
		if !bytes.Equal(got.(*image.RGBA).Pix, want.(*image.RGBA).Pix) {
			t.Fatalf("pixel mismatch for filter %d", first)
		}
	}
}

func TestDamagedRGB(t *testing.T) {
	crc := rgbFixture(t, 4, 0, false)
	crc[42] ^= 1
	for _, p := range [][]byte{crc, crc[:len(crc)-1], rgbFixture(t, 5, 0, false), rgbFixture(t, 0, -1, false), rgbFixture(t, 3, 1, false), rgbFixture(t, 0, 0, true)} {
		if _, err := Decode(p); err == nil {
			t.Fatal("accepted invalid PNG")
		}
	}
}
