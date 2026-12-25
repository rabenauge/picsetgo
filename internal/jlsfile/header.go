// Package jlsfile reads the JPEG-LS marker syntax (ITU-T T.87, Annex C).
package jlsfile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const maxHeader = 16 << 20
const maxMarkers = 65536
const sof = 0xf7

type Header struct {
	Width, Height, Precision, Channels int
	Near, Interleave, MaxVal           int
	Comments                           []string
}

type Stream struct {
	Header
	IDs         [3]byte
	Thresholds  [3]int
	Reset       int
	Order       []int
	seen        int
	headerBytes int
	markers     int
}

func u16(b []byte) int { return int(binary.BigEndian.Uint16(b)) }

func Match(b []byte) bool {
	return bytes.HasPrefix(b, []byte("\xff\xd8\xff")) && Probe(bytes.NewReader(b))
}

// Probe skips length-delimited APP and COM segments without searching their
// payloads. An embedded picture in an ordinary JPEG must not win detection.
func Probe(r io.ReaderAt) bool {
	var pair [2]byte
	if _, err := r.ReadAt(pair[:], 0); err != nil || u16(pair[:]) != 0xffd8 {
		return false
	}
	off := int64(2)
	for count := 0; count < maxMarkers && off < maxHeader; count++ {
		if _, err := r.ReadAt(pair[:], off); err != nil || pair[0] != 255 {
			return false
		}
		m := pair[1]
		if m == sof {
			return true
		}
		if m == 255 {
			off++
			continue
		}
		if !optional(m) && m != 0xf8 && m != 0xdd {
			return false
		}
		if _, err := r.ReadAt(pair[:], off+2); err != nil || u16(pair[:]) < 2 {
			return false
		}
		off += 2 + int64(u16(pair[:]))
	}
	return false
}

func optional(m byte) bool { return m >= 0xe0 && m <= 0xef || m == 0xfe }

var invalid = errors.New("jpegls: invalid header or scan order")

func Read(r io.Reader) (*Stream, error) {
	if r == nil {
		return nil, io.ErrUnexpectedEOF
	}
	var soi [2]byte
	if _, err := io.ReadFull(r, soi[:]); err != nil {
		return nil, err
	}
	if u16(soi[:]) != 0xffd8 {
		return nil, invalid
	}
	s := &Stream{Reset: 64}
	if err := s.Next(r); err != nil {
		return nil, err
	}
	return s, nil
}

// Next parses through SOS, leaving the reader at the first coded byte.
// An empty Order denotes EOI after all components have been seen.
func (s *Stream) Next(r io.Reader) error {
	s.Order = nil
	for {
		s.markers++
		if s.markers > maxMarkers {
			return invalid
		}
		var m [2]byte
		if _, err := io.ReadFull(r, m[:]); err != nil {
			return err
		}
		if m[0] != 255 {
			return invalid
		}
		for m[1] == 255 {
			s.headerBytes++
			s.markers++
			if s.markers > maxMarkers {
				return invalid
			}
			if _, err := io.ReadFull(r, m[1:]); err != nil {
				return err
			}
		}
		marker := m[1]
		if marker == 0xd9 {
			if s.Channels == 0 || s.seen != 1<<s.Channels-1 {
				return invalid
			}
			return nil
		}
		if _, err := io.ReadFull(r, m[:]); err != nil {
			return err
		}
		size := u16(m[:]) - 2
		s.headerBytes += 4 + size
		if size < 0 || s.headerBytes > maxHeader {
			return invalid
		}
		if optional(marker) && marker != 0xfe && marker != 0xe8 {
			if _, err := io.CopyN(io.Discard, r, int64(size)); err != nil {
				return err
			}
			continue
		}
		p := make([]byte, size)
		if _, err := io.ReadFull(r, p); err != nil {
			return err
		}
		switch marker {
		case sof:
			if s.Channels != 0 || size < 6 {
				return invalid
			}
			s.Precision, s.Height, s.Width, s.Channels = int(p[0]), u16(p[1:]), u16(p[3:]), int(p[5])
			if err := imagelimit.Dimensions(s.Width, s.Height); err != nil {
				return err
			}
			if s.Precision < 2 || s.Precision > 16 || s.Channels != 1 && s.Channels != 3 || size != 6+3*s.Channels {
				return fmt.Errorf("jpegls: unsupported frame with %d channels at %d bits", s.Channels, s.Precision)
			}
			s.MaxVal = 1<<s.Precision - 1
			for i := range s.Channels {
				id := p[6+i*3]
				if bytes.IndexByte(s.IDs[:i], id) >= 0 || p[7+i*3] != 0x11 || p[8+i*3] != 0 {
					return invalid
				}
				s.IDs[i] = id
			}
		case 0xf8:
			if s.seen != 0 || s.Channels == 0 || size != 11 || p[0] != 1 {
				return fmt.Errorf("jpegls: unsupported LSE segment")
			}
			s.MaxVal = u16(p[1:])
			for i := range 3 {
				s.Thresholds[i] = u16(p[3+i*2:])
			}
			s.Reset = u16(p[9:])
			if s.MaxVal < 1 || s.MaxVal >= 1<<s.Precision || s.Reset < 3 || s.Reset > max(255, s.MaxVal) {
				return invalid
			}
		case 0xe8:
			if bytes.HasPrefix(p, []byte("mrfx")) && (size != 5 || p[4] != 0) {
				return fmt.Errorf("jpegls: unsupported color transform")
			}
		case 0xfe:
			if len(s.Comments) < 1024 {
				if text := strings.Trim(string(p), " \r\n\x00"); text != "" {
					s.Comments = append(s.Comments, strings.ToValidUTF8(text, "�"))
				}
			}
		case 0xda:
			return s.scan(p)
		default:
			return fmt.Errorf("jpegls: unsupported marker FF%02X", marker)
		}
	}
}

func (s *Stream) scan(p []byte) error {
	if len(p) < 6 || len(p) != 4+2*int(p[0]) {
		return invalid
	}
	n := int(p[0])
	tail := p[len(p)-3:]
	near, ilv := int(tail[0]), int(tail[1])
	if n > s.Channels || ilv > 2 || (ilv == 0) != (n == 1) || n > 1 && n != s.Channels || near > s.MaxVal/2 || tail[2] != 0 {
		return invalid
	}
	if s.seen != 0 && (near != s.Near || ilv != s.Interleave) {
		return invalid
	}
	s.Near, s.Interleave = near, ilv
	low := near + 1
	for _, t := range s.Thresholds {
		if t != 0 {
			if t < low || t > s.MaxVal {
				return invalid
			}
			low = t
		}
	}
	for i := range n {
		c := bytes.IndexByte(s.IDs[:s.Channels], p[1+2*i])
		if c < 0 || s.seen&(1<<c) != 0 || p[2+2*i] != 0 {
			return invalid
		}
		s.seen |= 1 << c
		s.Order = append(s.Order, c)
	}
	return nil
}
