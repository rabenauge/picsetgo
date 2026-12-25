// Package serfile reads astronomy video headers and optional frame timestamps.
package serfile

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const Magic = "LUCAM-RECORDER"
const HeaderSize = 178
const TimeBase = 10000000

type Info struct {
	CameraID     uint32 `json:"cameraID"`
	ColorID      uint32 `json:"colorID"`
	Layout       string `json:"layout"`
	ByteOrder    string `json:"byteOrder"`
	Depth        int    `json:"depth"`
	Frames       int    `json:"frames"`
	Frame        int    `json:"frame"`
	Observer     string `json:"observer,omitempty"`
	Instrument   string `json:"instrument,omitempty"`
	Telescope    string `json:"telescope,omitempty"`
	StartLocal   string `json:"startLocal,omitempty"`
	StartUTC     string `json:"startUTC,omitempty"`
	TimestampUTC string `json:"timestampUTC,omitempty"`
}
type Header struct {
	Info
	Width, Height, Channels, Size int
	Raw                           [HeaderSize]byte
	Trailer                       []byte
}

var le = binary.LittleEndian

// SER records 100 ns ticks since 0001-01-01. Local time has no zone.
func date(ticks uint64, utc bool) string {
	if ticks == 0 || ticks > 3155378975999999999 {
		return ""
	}
	t := time.Unix(int64(ticks/TimeBase)-62135596800, int64(ticks%TimeBase)*100).UTC()
	if utc {
		return t.Format(time.RFC3339Nano)
	}
	return t.Format("2006-01-02T15:04:05.9999999")
}

func Parse(r io.Reader) (Header, error) {
	var h Header
	if r == nil {
		return h, io.ErrUnexpectedEOF
	}
	b := h.Raw[:]
	if _, err := io.ReadFull(r, b); err != nil {
		return h, err
	}
	if string(b[:14]) != Magic {
		return h, errors.New("SER: invalid signature")
	}
	h.CameraID, h.ColorID = le.Uint32(b[14:]), le.Uint32(b[18:])
	h.Layout = map[uint32]string{0: "Mono", 8: "RGGB", 9: "GRBG", 10: "GBRG", 11: "BGGR", 16: "CYYM", 17: "YCMY", 18: "YMCY", 19: "MYYC", 100: "RGB", 101: "BGR"}[h.ColorID]
	h.Channels = 1
	if h.ColorID >= 100 {
		h.Channels = 3
	}
	h.ByteOrder = "little"
	// Follow SER Player and Siril's de facto flag convention.
	if le.Uint32(b[22:]) == 1 {
		h.ByteOrder = "big"
	}
	h.Width, h.Height = int(le.Uint32(b[26:])), int(le.Uint32(b[30:]))
	h.Depth, h.Frames = int(le.Uint32(b[34:])), int(le.Uint32(b[38:]))
	if h.Layout == "" || le.Uint32(b[22:]) > 1 || h.Depth < 1 || h.Depth > 16 || h.Frames < 1 || h.Frames > 65535 {
		return h, errors.New("SER: invalid format or frame count")
	}
	if err := imagelimit.Dimensions(h.Width, h.Height); err != nil {
		return h, err
	}
	size, err := imagelimit.Bytes(h.Width, h.Height, h.Channels, (h.Depth+7)/8)
	if err != nil {
		return h, err
	}
	h.Size = size
	text := func(i int) string {
		s, _, _ := strings.Cut(string(b[i:i+40]), "\x00")
		return strings.ToValidUTF8(strings.TrimSpace(s), "�")
	}
	h.Observer, h.Instrument, h.Telescope = text(42), text(82), text(122)
	h.StartLocal, h.StartUTC = date(le.Uint64(b[162:]), false), date(le.Uint64(b[170:]), true)
	return h, nil
}
func (h Header) End() int64 { return HeaderSize + int64(h.Size)*int64(h.Frames) }
func (h *Header) ReadTrailer(r io.ReaderAt, size int64) error {
	if size < h.End() {
		return io.ErrUnexpectedEOF
	}
	if size == h.End() {
		return nil
	}
	if size-h.End() != int64(8*h.Frames) {
		return fmt.Errorf("SER: invalid timestamp trailer length %d", size-h.End())
	}
	h.Trailer = make([]byte, 8*h.Frames)
	_, err := r.ReadAt(h.Trailer, h.End())
	return err
}
func (h Header) At(i int) Info {
	v := h.Info
	v.Frame = i
	if len(h.Trailer) > 0 {
		v.TimestampUTC = date(le.Uint64(h.Trailer[8*i:]), true)
	}
	return v
}
func (h Header) Ticks(i int) uint32 {
	if len(h.Trailer) == 0 || i+1 >= h.Frames {
		return 0
	}
	a, b := le.Uint64(h.Trailer[i*8:]), le.Uint64(h.Trailer[(i+1)*8:])
	if a == 0 || b <= a || b-a > math.MaxUint32 {
		return 0
	}
	return uint32(b - a)
}
