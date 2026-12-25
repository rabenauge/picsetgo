package testfixture

import (
	"bytes"
	"encoding/base64"
)

// JPEGLS is a 3x2 RGB image encoded with CharLS 2.4.2 (sample interleave).
func JPEGLS() []byte {
	b, _ := base64.StdEncoding.DecodeString("/9j/9wARCAACAAMDAREAAhEAAxEA/9oADAMBAAIAAwAAAgBZWyuBwAIAAACiyIAALaj/2Q==")
	return b
}

// ScitexCT has three pixels per row and deliberately nonzero padding.
func ScitexCT() []byte {
	b := bytes.Repeat([]byte{' '}, 2048)
	copy(b, "Press proof")
	copy(b[80:], "CT")
	copy(b[1024:], "\x01\x04\x00\x0f+2.0000000E+00+3.0000000E+00000000000002000000000003")
	for i := range 8 {
		b = append(b, byte(i*10), byte(i*10+1), byte(i*10+2), 99)
	}
	return b
}
