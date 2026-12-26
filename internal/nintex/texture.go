// Package nintex parses Nintendo texture headers independently of the decoders.
package nintex

import (
	"encoding/binary"
	"errors"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

var (
	be        = binary.BigEndian
	le        = binary.LittleEndian
	errHeader = errors.New("invalid texture header")
)

type Span struct{ Start, Size int64 }

type Texture struct {
	LittleEndian                                 bool
	Width, Height                                int
	Levels                                       []Span
	ID, Version, Alignment, Mode, Swizzle, Pitch uint32
	Format                                       Format
	Channels                                     [4]byte
	GX                                           gxtexture.PixelFormat
	Palette                                      gxtexture.PaletteFormat
	Entries                                      int
}

func (t Texture) Dimensions(level int) (int, int) {
	return max(1, t.Width>>level), max(1, t.Height>>level)
}

func (t *Texture) initLevels(n, limit uint32) error {
	if err := imagelimit.Dimensions(t.Width, t.Height); err != nil {
		return err
	}
	if n == 0 || n > limit || n > uint32(bits.Len(uint(max(t.Width, t.Height)))) {
		return errors.New("invalid texture mip count")
	}
	t.Levels = make([]Span, n)
	return nil
}

// Open scans the block headers. Seekable inputs skip image data without
// reading it. On a pipe only the descriptors need to stay in memory.
func Open(key string, r io.Reader) ([]Texture, error) {
	return open(key, r, false)
}

// First stops at the first texture descriptor for DecodeConfig. Image block
// bounds and the remaining descriptors are checked when opening the file.
func First(key string, r io.Reader) (Texture, error) {
	ts, err := open(key, r, true)
	if err != nil {
		return Texture{}, err
	}
	return ts[0], nil
}

func open(key string, r io.Reader, headerOnly bool) ([]Texture, error) {
	if r == nil {
		return nil, errHeader
	}
	s, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	if s != nil {
		r = s
	}
	switch key {
	case "txtr":
		var b [20]byte
		if _, err = io.ReadFull(r, b[:12]); err != nil {
			return nil, err
		}
		if id := be.Uint32(b[:]); id >= 4 && id <= 6 {
			if _, err = io.ReadFull(r, b[12:]); err != nil {
				return nil, err
			}
		}
		t, err := txtr(b[:])
		if err != nil {
			return nil, err
		}
		if !headerOnly && s != nil && !t.matchesSize(s.Size()) {
			return nil, errHeader
		}
		return []Texture{t}, nil
	case "bflim":
		var tail []byte
		var size int64
		if s == nil {
			tail, size, err = imagelimit.ReadTail(r, 40)
		} else {
			size = s.Size()
			if size < 40 {
				return nil, io.ErrUnexpectedEOF
			}
			tail = make([]byte, 40)
			_, err = s.ReadAt(tail, size-40)
		}
		if err != nil {
			return nil, err
		}
		t, err := bflim(tail, size)
		if err != nil {
			return nil, err
		}
		return []Texture{t}, nil
	case "gtx", "xtx":
		return blocks(r, s, key == "gtx", headerOnly)
	}
	return nil, errHeader
}

func MatchBFLIM(b []byte) bool {
	if len(b) < 40 {
		return false
	}
	h := b[len(b)-40:]
	return string(h[:4]) == "FLIM" && string(h[20:24]) == "imag"
}

func bflim(b []byte, size int64) (Texture, error) {
	var t Texture
	if !MatchBFLIM(b) {
		return t, errHeader
	}
	var o binary.ByteOrder = be
	if be.Uint16(b[4:]) == 0xfffe {
		o = le
		t.LittleEndian = true
	}
	if o.Uint16(b[4:]) != 0xfeff || o.Uint16(b[6:]) != 20 || int64(o.Uint32(b[12:])) != size ||
		o.Uint16(b[16:]) != 1 || o.Uint32(b[24:]) != 16 || int64(o.Uint32(b[36:])) != size-40 || size <= 40 {
		return t, errHeader
	}
	t.Width, t.Height = int(o.Uint16(b[28:])), int(o.Uint16(b[30:]))
	t.Version, t.Alignment = o.Uint32(b[8:]), uint32(o.Uint16(b[32:]))
	t.ID, t.Mode, t.Swizzle = uint32(b[34]), uint32(b[35]&31), uint32(b[35]>>5)<<8
	if err := t.initLevels(1, 1); err != nil {
		return t, err
	}
	t.Levels[0].Size = size - 40
	t.Format, t.Channels = flimFormat(t.ID)
	return t, nil
}

func MatchTXTR(b []byte, size int64) bool {
	if len(b) < 12 || be.Uint32(b) > 10 {
		return false
	}
	t, err := txtr(b)
	return err == nil && t.matchesSize(size)
}

func (t Texture) matchesSize(size int64) bool {
	last := t.Levels[len(t.Levels)-1]
	end := last.Start + last.Size
	return size == end || size == (end+31)&^31
}

func txtr(b []byte) (Texture, error) {
	var t Texture
	formats := [...]gxtexture.PixelFormat{
		gxtexture.I4, gxtexture.I8, gxtexture.IA4, gxtexture.IA8,
		gxtexture.C4, gxtexture.C8, gxtexture.C14X2, gxtexture.RGB565,
		gxtexture.RGB5A3, gxtexture.RGBA8, gxtexture.CMPR,
	}
	t.ID = be.Uint32(b)
	if t.ID >= uint32(len(formats)) {
		return t, errHeader
	}
	t.GX = formats[t.ID]
	t.Width, t.Height = int(be.Uint16(b[4:])), int(be.Uint16(b[6:]))
	if err := t.initLevels(be.Uint32(b[8:]), 16); err != nil {
		return t, err
	}
	off := int64(12)
	if limit := t.GX.PaletteLimit(); limit > 0 {
		if len(b) < 20 {
			return t, io.ErrUnexpectedEOF
		}
		t.Palette = gxtexture.PaletteFormat(be.Uint32(b[12:]))
		count := uint32(be.Uint16(b[16:])) * uint32(be.Uint16(b[18:]))
		if t.Palette > gxtexture.PaletteRGB5A3 || count == 0 || count > uint32(limit) {
			return t, errors.New("invalid TXTR palette")
		}
		t.Entries = int(count)
		off = 20 + 2*int64(count)
	}
	for i := range t.Levels {
		n, err := t.GX.ByteSize(t.Dimensions(i))
		if err != nil {
			return t, err
		}
		t.Levels[i] = Span{off, int64(n)}
		off += int64(n)
	}
	return t, nil
}

func (t Texture) ByteOrder() string {
	if t.LittleEndian {
		return "little"
	}
	return "big"
}

func (t Texture) Flags(key string, index int) map[string]uint32 {
	flags := map[string]uint32{"formatID": t.ID, "version": t.Version, "alignment": t.Alignment, "textureIndex": uint32(index)}
	if key == "xtx" {
		flags["blockHeightLog2"] = t.Mode
	} else {
		flags["tileMode"], flags["bankSwizzle"] = t.Mode, t.Swizzle
		if key == "gtx" {
			flags["pitch"] = t.Pitch
		}
	}
	return flags
}
