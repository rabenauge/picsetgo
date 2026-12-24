package testfixture

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"testing"
)

// MPO builds a disparity pair with distinct comments, image sizes and samples.
// The second view has its own EXIF orientation. One byte separates the JPEGs.
func MPO(t testing.TB, o binary.ByteOrder) []byte {
	t.Helper()
	picture := func(w int, value byte, comment string) []byte {
		src := image.NewGray(image.Rect(0, 0, w, 1))
		for i := range src.Pix {
			src.Pix[i] = value
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 100}); err != nil {
			t.Fatal(err)
		}
		hdr := binary.BigEndian.AppendUint16([]byte{255, 216, 255, 254}, uint16(len(comment)+2))
		return append(append(hdr, comment...), buf.Bytes()[2:]...)
	}
	first, second := picture(2, 32, "first"), picture(3, 192, "second")
	exif := []byte("\xff\xd8\xff\xe1\x00\x22Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	second = append(exif, second[2:]...)
	b := make([]byte, 82)
	copy(b, "II")
	if o == binary.BigEndian {
		copy(b, "MM")
	}
	o.PutUint16(b[2:], 42)
	o.PutUint32(b[4:], 8)
	o.PutUint16(b[8:], 3)
	for i, tag := range []uint16{0xb000, 0xb001, 0xb002} {
		row := b[10+i*12:]
		o.PutUint16(row, tag)
		o.PutUint16(row[2:], []uint16{7, 4, 7}[i])
		o.PutUint32(row[4:], []uint32{4, 1, 32}[i])
	}
	copy(b[18:], "0100")
	o.PutUint32(b[30:], 2)
	o.PutUint32(b[42:], 50)
	n := len(first) + len(b) + 8
	o.PutUint32(b[50:], 0x20020002)
	o.PutUint32(b[54:], uint32(n))
	o.PutUint32(b[66:], 0x20002)
	o.PutUint32(b[70:], uint32(len(second)))
	o.PutUint32(b[74:], uint32(n+1-10))
	out := append([]byte("\xff\xd8\xff\xe2\x00\x58MPF\x00"), b...)
	out = append(out, first[2:]...)
	return append(append(out, 0), second...)
}
