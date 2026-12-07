package jpeg2000

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"

	"github.com/rabenauge/picsetgo/internal/jpeg2000"
)

// The backend writes straight RGBA samples but omits the JP2 channel definition.
// Mark the fourth component as whole-image opacity for independent readers.
func writeJP2Alpha(w io.Writer, data []byte) error {
	for rest := data; len(rest) > 0; {
		kind, body, tail, err := jpeg2000.ReadBox(rest)
		if err != nil {
			return err
		}
		if kind == "jp2h" {
			cdef := []byte{
				0, 0, 0, 34, 'c', 'd', 'e', 'f', 0, 4,
				0, 0, 0, 0, 0, 1, // channel 0: red
				0, 1, 0, 0, 0, 2, // channel 1: green
				0, 2, 0, 0, 0, 3, // channel 2: blue
				0, 3, 0, 1, 0, 0, // channel 3: straight alpha for all colors
			}
			binary.BigEndian.PutUint32(rest, uint32(8+len(body)+len(cdef)))
			for _, part := range [][]byte{data[:len(data)-len(tail)], cdef, tail} {
				if _, err := bytes.NewReader(part).WriteTo(w); err != nil {
					return err
				}
			}
			return nil
		}
		rest = tail
	}
	return errors.New("encoder produced no JP2 header")
}
