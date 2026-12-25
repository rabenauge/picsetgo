// Package sctfile reads Scitex HandShake continuous-tone headers.
package sctfile

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const HeaderSize = 2048

type Header struct {
	Name                    string
	Width, Height, Channels int
	Separations             uint16
	Units                   byte
}

func Match(b []byte) bool {
	if len(b) < 82 || string(b[80:82]) != "CT" {
		return false
	}
	// CT alone is weak. The preceding image name is a padded text field.
	for _, c := range b[:80] {
		if c != 0 && c < 32 {
			return false
		}
	}
	return true
}

func dimension(b []byte) int {
	n, err := strconv.ParseUint(strings.TrimPrefix(string(bytes.Trim(b, " \x00")), "+"), 10, 31)
	if err != nil {
		return 0
	}
	return int(n)
}

func Parse(b []byte) (Header, error) {
	if len(b) < HeaderSize {
		return Header{}, io.ErrUnexpectedEOF
	}
	if !Match(b) {
		return Header{}, fmt.Errorf("sct: missing CT signature")
	}
	h := Header{
		Name:  strings.ToValidUTF8(string(bytes.Trim(b[:80], " \x00")), "�"),
		Width: dimension(b[1068:1080]), Height: dimension(b[1056:1068]),
		Channels: int(b[1025]), Separations: binary.BigEndian.Uint16(b[1026:]), Units: b[1024],
	}
	if h.Channels != 1 && h.Channels != 3 && h.Channels != 4 {
		return Header{}, fmt.Errorf("sct: unsupported channel count %d", h.Channels)
	}
	// The standard four process separations are C, M, Y and K.
	// Some writers leave the mask unset.
	if h.Channels == 4 && h.Separations != 0 && h.Separations != 15 {
		return Header{}, fmt.Errorf("sct: unsupported separation mask %#x", h.Separations)
	}
	return h, imagelimit.Dimensions(h.Width, h.Height)
}
