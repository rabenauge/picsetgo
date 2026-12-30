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

	"github.com/rabenauge/picsetgo/internal/previewscale"
)

func rgbFixture(t *testing.T, first byte, adjust int, corrupt bool) []byte {
	return truecolorFixture(t, first, adjust, corrupt, 2, false)
}

func truecolorFixture(t *testing.T, first byte, adjust int, corrupt bool, kind byte, metadata bool) []byte {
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
	chunk("IHDR", append(header, 8, kind, 0, 0, 0))
	channels := 3
	if kind == 6 {
		channels = 4
	}
	b := make([]byte, h*(1+w*channels)+adjust)
	rand.NewChaCha8([32]byte{2}).Read(b)
	for i := range h {
		b[i*(1+w*channels)] = (byte(i) + first) % 5
	}
	b[0] = first
	if metadata {
		chunk("tEXt", []byte("Description\x00fixture"))
		if kind == 2 {
			chunk("tRNS", []byte{0, b[1], 0, b[2], 0, b[3]})
		} else {
			b[4] = 0
		}
	}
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
	if metadata {
		chunk("tEXt", []byte("Comment\x00trailer"))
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

func TestTruecolorTransparency(t *testing.T) {
	for _, kind := range []byte{2, 6} {
		for first := range byte(5) {
			data := truecolorFixture(t, first, 0, false, kind, true)
			want, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeRGB(data)
			if got == nil || err != nil || !bytes.Equal(got.(*image.NRGBA).Pix, want.(*image.NRGBA).Pix) || got.(*image.NRGBA).Pix[3] != 0 {
				t.Fatalf("type %d filter %d: %v", kind, first, err)
			}
			data[bytes.Index(data, []byte("trailer"))] ^= 1
			if got, _ := decodeRGB(data); got != nil {
				t.Fatal("ignored metadata CRC")
			}
		}
	}
}

func TestImageDataFallback(t *testing.T) {
	chunk := func(kind string, body ...byte) []byte {
		p := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
		p = append(p, kind...)
		p = append(p, body...)
		return binary.BigEndian.AppendUint32(p, crc32.ChecksumIEEE(p[4:]))
	}
	idat := chunk("IDAT", 3)
	key := chunk("tRNS", 0, 1, 0, 2, 0, 3)
	for _, chunks := range [][][]byte{
		{chunk("acTL", 1), idat},
		{idat, chunk("tEXt", 1), idat},
		{key, key, idat},
		{idat, key},
		{chunk("tRNS", 1), idat},
		{idat, []byte{255}},
	} {
		if data, _ := imageData(bytes.Join(chunks, nil), false); data != nil {
			t.Fatalf("accepted unsupported chunk sequence %x", chunks)
		}
	}
	if data, _ := imageData(append(key, idat...), true); data != nil {
		t.Fatal("accepted tRNS with alpha")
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

func TestPreviewRows(t *testing.T) {
	for _, kind := range []byte{2, 6} {
		for _, metadata := range []bool{false, true} {
			data := truecolorFixture(t, 4, 0, false, kind, metadata)
			full, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			box := image.Pt(53, 100)
			want := previewscale.Shrink(full, previewscale.Fit(full.Bounds().Size(), box))
			got, err := Preview(t.Context(), data, box)
			if err != nil || got == nil || got.Bounds() != want.Bounds() || !bytes.Equal(got.(*image.NRGBA).Pix, want.Pix) {
				t.Fatalf("kind %d metadata %v: %v", kind, metadata, err)
			}
		}
	}
	for _, bad := range [][]byte{rgbFixture(t, 0, 1, false), rgbFixture(t, 0, -1, false), rgbFixture(t, 0, 0, true), rgbFixture(t, 5, 0, false)} {
		if _, err := Preview(t.Context(), bad, image.Pt(1, 1)); err == nil {
			t.Fatal("accepted corrupt stream")
		}
	}
}
