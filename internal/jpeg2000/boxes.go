package jpeg2000

import (
	"encoding/binary"
	"errors"

	"github.com/rabenauge/picsetgo/internal/bmff"
)

// ReadBox splits normal, extended-size and final zero-length JP2 boxes.
func ReadBox(data []byte) (kind string, payload, rest []byte, err error) {
	header, size, err := bmff.Header(data, uint64(len(data)))
	if err != nil {
		if err == bmff.ErrBoxSize {
			err = errors.New("invalid JP2 box size")
		}
		return "", nil, nil, err
	}
	return string(data[4:8]), data[header:size], data[size:], nil
}

func jp2Channels(data []byte, count int) (bool, error) {
	for len(data) > 0 {
		kind, payload, rest, err := ReadBox(data)
		if err != nil {
			return false, err
		}
		data = rest
		if kind != "jp2h" {
			continue
		}
		associated := false
		for len(payload) > 0 {
			kind, body, rest, err := ReadBox(payload)
			if err != nil {
				return false, err
			}
			payload = rest
			switch kind {
			case "pclr", "cmap":
				return false, errors.New("unsupported JP2 palette or component mapping")
			case "cdef":
				if len(body) < 2 || len(body) != 2+6*int(binary.BigEndian.Uint16(body)) {
					return false, errors.New("invalid JP2 channel definitions")
				}
				for entry := body[2:]; len(entry) > 0; entry = entry[6:] {
					channel, t, assoc := int(binary.BigEndian.Uint16(entry)), binary.BigEndian.Uint16(entry[2:]), binary.BigEndian.Uint16(entry[4:])
					switch {
					case t == 0 && channel < count && int(assoc) == channel+1:
					case (t == 1 || t == 2) && count%2 == 0 && channel == count-1 && assoc == 0:
						associated = t == 2
					default:
						return false, errors.New("unsupported JP2 channel assignment")
					}
				}
			}
		}
		return associated, nil
	}
	return false, errors.New("missing JP2 header")
}
