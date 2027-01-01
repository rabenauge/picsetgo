package jpeg2000

import (
	"bytes"
	"encoding/binary"
	"io"

	codec "github.com/mrjoshuak/go-jpeg2000"
)

// Metadata avoids buffering all compressed tiles for each dimension and
// precision check. The codec's header parser stops at the first SOT marker,
// but its reader normally copies the entire J2K stream or jp2c box first.
func Metadata(data []byte) (*codec.Metadata, error) {
	return codec.DecodeMetadata(metadataReader(data))
}

func metadataReader(data []byte) io.Reader {
	if bytes.HasPrefix(data, []byte(J2KSignature)) {
		return bytes.NewReader(mainHeader(data))
	}
	if bytes.HasPrefix(data, []byte(JP2Signature)) {
		for rest := data; len(rest) > 0; {
			name, p, next, err := ReadBox(rest)
			if err != nil {
				break
			}
			if name == "jp2c" {
				header := mainHeader(p)
				if len(header) == len(p) {
					break
				}
				// Expose the original container headers and a shortened jp2c
				// to the metadata reader only. Pixel decoding gets the full file.
				size := binary.BigEndian.AppendUint32(nil, uint32(8+len(header)))
				box := append(size, "jp2c"...)
				return io.MultiReader(bytes.NewReader(data[:len(data)-len(rest)]), bytes.NewReader(box), bytes.NewReader(header))
			}
			rest = next
		}
	}
	return bytes.NewReader(data)
}

// Follow marker lengths so a marker-like sequence in a comment cannot
// truncate the header. Let the original parser diagnose malformed input.
func mainHeader(stream []byte) []byte {
	if !bytes.HasPrefix(stream, []byte(J2KSignature)) {
		return stream
	}
	for pos := 2; pos <= len(stream)-4 && stream[pos] == 0xff; {
		if stream[pos+1] == 0x90 {
			return stream[:pos+2]
		}
		n := int(binary.BigEndian.Uint16(stream[pos+2:]))
		if n < 2 || n > len(stream)-pos-2 {
			break
		}
		pos += 2 + n
	}
	return stream
}

func codestream(data []byte) []byte {
	if bytes.HasPrefix(data, []byte(JP2Signature)) {
		for len(data) > 0 {
			kind, payload, rest, err := ReadBox(data)
			if err != nil {
				return nil
			}
			if kind == "jp2c" {
				return payload
			}
			data = rest
		}
	}
	return data
}

// standardBlocks recognizes the common Part 1 layout. Only these files
// can bypass the HT decoder lock. Keep capability extensions, component
// overrides, unfamiliar markers and malformed headers on the guarded path.
func standardBlocks(data []byte) bool {
	data = codestream(data)
	if !bytes.HasPrefix(data, []byte(J2KSignature)) {
		return false
	}
	cod := false
	for data = data[2:]; len(data) >= 4 && data[0] == 0xff; {
		if data[1] == 0x90 {
			return cod
		}
		n := 2 + int(binary.BigEndian.Uint16(data[2:]))
		if n < 4 || n > len(data) {
			return false
		}
		switch data[1] {
		case 0x52: // COD, including SPcod's code-block style
			if cod || n < 14 || data[12]&0x40 != 0 {
				return false
			}
			cod = true
		case 0x51, 0x5c, 0x5d, 0x64: // SIZ, QCD, QCC, COM
		default:
			return false
		}
		data = data[n:]
	}
	return false
}
