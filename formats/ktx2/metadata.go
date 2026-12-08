package ktx2

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

type displayMetadata struct {
	orientation, swizzle string
	premultiplied        bool
	srgb, linearBT709    bool
	basisChannels        basisChannels
}

func (h textureHeader) readDescriptor(r io.Reader) (displayMetadata, error) {
	m := displayMetadata{orientation: "rd", swizzle: "rgba"}
	descriptor := &io.LimitedReader{R: r, N: h.dfdBytes}
	if err := m.readDescriptor(descriptor, h); err != nil {
		return m, fmt.Errorf("invalid KTX2 data format descriptor: %w", err)
	}
	m.srgb = m.srgb || h.format.srgb
	m.linearBT709 = m.linearBT709 && (h.vkFormat == 0 || strings.Contains(h.format.name, "_UNORM"))
	return m, nil
}

func (h textureHeader) readDisplayMetadata(r io.Reader) (displayMetadata, error) {
	m, err := h.readDescriptor(r)
	if err != nil {
		return m, err
	}
	keys := &io.LimitedReader{R: r, N: h.kvdBytes}
	for keys.N > 0 {
		if err := m.readKeyValue(keys); err != nil {
			return m, fmt.Errorf("invalid KTX2 key/value data: %w", err)
		}
	}
	return m, nil
}

func (m *displayMetadata) readDescriptor(r *io.LimitedReader, h textureHeader) error {
	length := r.N
	var word [4]byte
	if _, err := io.ReadFull(r, word[:]); err != nil {
		return err
	}
	if int64(binary.LittleEndian.Uint32(word[:])) != length {
		return errors.New("total descriptor length does not match the file header")
	}
	first := true
	for r.N > 0 {
		var header [8]byte
		available := r.N
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return err
		}
		size := int64(binary.LittleEndian.Uint16(header[6:]))
		if size < 8 || size%4 != 0 || size > available {
			return errors.New("invalid descriptor block length")
		}
		body := size - int64(len(header))
		if first {
			// A basic Khronos descriptor must precede any additional blocks.
			var basic [16]byte
			if binary.LittleEndian.Uint32(header[:]) != 0 || body < int64(len(basic)) {
				return errors.New("missing basic descriptor block")
			}
			if _, err := io.ReadFull(r, basic[:]); err != nil {
				return err
			}
			m.srgb = basic[2] == 2
			m.linearBT709 = basic[1] == 1 && basic[2] == 1
			m.premultiplied = basic[3]&1 != 0
			body -= int64(len(basic))
			if h.vkFormat == 0 {
				channels, err := readBasisChannels(r, h.scheme, basic, body)
				if err != nil {
					return err
				}
				m.basisChannels = channels
				body = 0
			} else if basic[0] == modelETC1S || basic[0] == modelUASTC {
				return errors.New("Basis Universal color models require VK_FORMAT_UNDEFINED")
			}
			first = false
		}
		if _, err := io.CopyN(io.Discard, r, body); err != nil {
			return err
		}
	}
	return nil
}

func (m *displayMetadata) readKeyValue(r *io.LimitedReader) error {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	length := int64(binary.LittleEndian.Uint32(header[:]))
	padded := (length + 3) &^ 3
	if length < 2 || padded > r.N {
		return errors.New("invalid key/value length")
	}
	// The display keys and their complete string values fit in this prefix.
	// Other values can be skipped without allocating according to their length.
	var prefix [20]byte
	n := min(length, int64(len(prefix)))
	if _, err := io.ReadFull(r, prefix[:n]); err != nil {
		return err
	}
	sep := bytes.IndexByte(prefix[:n], 0)
	if sep == 0 {
		return errors.New("invalid key")
	}
	// Unknown keys may be longer than the prefix, but their terminator
	// must still occur within the entry rather than in its padding.
	if sep < 0 {
		var chunk [1024]byte
		for sep < 0 && n < length {
			size := min(length-n, int64(len(chunk)))
			if _, err := io.ReadFull(r, chunk[:size]); err != nil {
				return err
			}
			sep = bytes.IndexByte(chunk[:size], 0)
			n += size
		}
		if sep < 0 {
			return errors.New("unterminated key")
		}
		_, err := io.CopyN(io.Discard, r, padded-n)
		return err
	}
	if sep > 0 {
		key := string(prefix[:sep])
		value := strings.TrimSuffix(string(prefix[sep+1:n]), "\x00")
		switch key {
		case "KTXorientation":
			if n != length || len(value) != 2 || !strings.ContainsRune("rl", rune(value[0])) || !strings.ContainsRune("du", rune(value[1])) {
				return errors.New("invalid KTXorientation")
			}
			m.orientation = value
		case "KTXswizzle":
			if n != length || len(value) != 4 {
				return errors.New("invalid KTXswizzle")
			}
			for _, channel := range value {
				if !strings.ContainsRune("rgba01", channel) {
					return errors.New("invalid KTXswizzle")
				}
			}
			m.swizzle = value
		}
	}
	_, err := io.CopyN(io.Discard, r, padded-n)
	return err
}
