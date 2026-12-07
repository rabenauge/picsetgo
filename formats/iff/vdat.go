package iff

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// VDAT is the vertical word-oriented compression used by Deluxe Paint on the
// Atari ST. A compression-2 BODY contains one nested VDAT chunk per bitplane.
func unpackVDATBody(src []byte, rowBytes, rowStride, planes, height int) ([]byte, error) {
	expected, err := imagelimit.Bytes(rowStride, height)
	if err != nil {
		return nil, fmt.Errorf("invalid VDAT bitmap size: %w", err)
	}
	planeBytes, err := imagelimit.Bytes(rowBytes, height)
	if err != nil {
		return nil, fmt.Errorf("invalid VDAT plane size: %w", err)
	}
	out := make([]byte, expected)
	pos := 0
	for plane := 0; plane < planes; plane++ {
		if pos+8 > len(src) {
			return nil, fmt.Errorf("VDAT BODY has %d planes, need %d", plane, planes)
		}
		id := string(src[pos : pos+4])
		if id != "VDAT" {
			return nil, fmt.Errorf("expected VDAT chunk for plane %d, got %q", plane, id)
		}
		size := uint64(binary.BigEndian.Uint32(src[pos+4 : pos+8]))
		chunkEnd64 := uint64(pos) + 8 + size
		if size > imagelimit.MaxBytes || chunkEnd64 > uint64(len(src)) {
			return nil, fmt.Errorf("VDAT chunk for plane %d is truncated or too large", plane)
		}
		chunkEnd := int(chunkEnd64)
		vertical, err := unpackVDATPlane(src[pos+8:chunkEnd], planeBytes)
		if err != nil {
			return nil, fmt.Errorf("decode VDAT plane %d: %w", plane, err)
		}

		verticalPos := 0
		for x := 0; x < rowBytes; x += 2 {
			for y := 0; y < height; y++ {
				dst := y*rowStride + plane*rowBytes + x
				copy(out[dst:dst+2], vertical[verticalPos:verticalPos+2])
				verticalPos += 2
			}
		}
		next := chunkEnd + int(size&1)
		if next > len(src) {
			return nil, fmt.Errorf("VDAT chunk for plane %d is missing its pad byte", plane)
		}
		pos = next
	}
	if pos != len(src) {
		return nil, fmt.Errorf("VDAT BODY has %d trailing bytes after %d planes", len(src)-pos, planes)
	}
	return out, nil
}

func unpackVDATPlane(src []byte, expected int) ([]byte, error) {
	if len(src) < 2 {
		return nil, errors.New("missing command-stream size")
	}
	commandEnd := int(binary.BigEndian.Uint16(src[:2]))
	if commandEnd < 2 || commandEnd > len(src) {
		return nil, fmt.Errorf("invalid command-stream end %d", commandEnd)
	}
	dataPos := commandEnd
	if dataPos%2 != 0 {
		dataPos++
	}
	if dataPos > len(src) {
		return nil, errors.New("missing word data stream")
	}

	out := make([]byte, 0, expected)
	readWord := func() (uint16, error) {
		if dataPos+2 > len(src) {
			return 0, errors.New("word data stream is truncated")
		}
		word := binary.BigEndian.Uint16(src[dataPos : dataPos+2])
		dataPos += 2
		return word, nil
	}
	readCount := func() (int, error) {
		word, err := readWord()
		return int(word), err
	}
	emit := func(word uint16, count int) error {
		bytesToAdd, err := imagelimit.Bytes(count, 2)
		if err != nil || bytesToAdd > expected-len(out) {
			return errors.New("decompressed VDAT plane exceeds expected size")
		}
		for i := 0; i < count; i++ {
			out = append(out, byte(word>>8), byte(word))
		}
		return nil
	}

	for commandPos := 2; commandPos < commandEnd && len(out) < expected; commandPos++ {
		command := int(int8(src[commandPos]))
		switch {
		case command == 0:
			count, err := readCount()
			if err != nil {
				return nil, err
			}
			for i := 0; i < count; i++ {
				word, err := readWord()
				if err != nil {
					return nil, err
				}
				if err := emit(word, 1); err != nil {
					return nil, err
				}
			}
		case command == 1:
			count, err := readCount()
			if err != nil {
				return nil, err
			}
			word, err := readWord()
			if err != nil {
				return nil, err
			}
			if err := emit(word, count); err != nil {
				return nil, err
			}
		case command < 0:
			for i := 0; i < -command; i++ {
				word, err := readWord()
				if err != nil {
					return nil, err
				}
				if err := emit(word, 1); err != nil {
					return nil, err
				}
			}
		default:
			word, err := readWord()
			if err != nil {
				return nil, err
			}
			if err := emit(word, command); err != nil {
				return nil, err
			}
		}
	}
	if len(out) != expected {
		return nil, fmt.Errorf("decompressed VDAT plane has %d bytes, need %d", len(out), expected)
	}
	return out, nil
}
