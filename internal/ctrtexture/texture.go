// Package ctrtexture reads Nintendo 3DS layout images and texture packages.
// Both containers store PICA200 tiles, but their format numbers differ.
package ctrtexture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"golang.org/x/text/encoding/japanese"
)

var le = binary.LittleEndian

// Format uses the GPU numbering stored in CTPK.
type Format uint32

const (
	RGBA8 Format = iota
	RGB8
	RGBA5551
	RGB565
	RGBA4444
	LA8
	HILO8
	L8
	A8
	LA4
	L4
	A4
	ETC1
	ETC1A4
)

var formats = [...]struct {
	name string
	bpp  int
}{
	{"RGBA8", 32}, {"RGB8", 24}, {"RGBA5551", 16}, {"RGB565", 16}, {"RGBA4444", 16},
	{"LA8", 16}, {"HILO8", 16}, {"L8", 8}, {"A8", 8}, {"LA4", 8}, {"L4", 4}, {"A4", 4},
	{"ETC1", 4}, {"ETC1A4", 8},
}

func (f Format) String() string {
	if f > ETC1A4 {
		return "unknown"
	}
	return formats[f].name
}

func (f Format) Bits() int {
	if f > ETC1A4 {
		return 0
	}
	return formats[f].bpp
}

const Swizzle = "Morton 8x8"

type Texture struct {
	Width, Height, Levels int
	Index, Count          int
	Name                  string
	Format                Format
	ID, Version           uint32
	Type, Orientation     byte
	Alignment             uint16
	Timestamp             uint32
	Start, Size           int64
	levelSizes            []uint32
}

const FooterSize = 40

func MatchFooter(b []byte) bool {
	return len(b) == FooterSize && string(b[:4]) == "CLIM" && string(b[20:24]) == "imag"
}

func BCLIM(b []byte, size int64) (Texture, error) {
	if !MatchFooter(b) || le.Uint16(b[4:]) != 0xfeff || le.Uint16(b[6:]) != 20 ||
		int64(le.Uint32(b[12:])) != size || le.Uint32(b[16:]) != 1 || le.Uint32(b[24:]) != 16 {
		return Texture{}, errors.New("invalid BCLIM footer")
	}
	t := Texture{Width: int(le.Uint16(b[28:])), Height: int(le.Uint16(b[30:])), Count: 1, Levels: 1,
		Version: le.Uint32(b[8:]), ID: uint32(b[32]), Orientation: b[33], Alignment: le.Uint16(b[34:]),
		Size: int64(le.Uint32(b[36:]))}
	if t.Size == 0 || t.Size > size-FooterSize || t.Width == 0 || t.Height == 0 {
		return Texture{}, errors.New("invalid BCLIM image dimensions or data size")
	}
	order := [...]Format{L8, A8, LA4, LA8, HILO8, RGB565, RGB8, RGBA5551, RGBA4444, RGBA8, ETC1, ETC1A4, L4, A4}
	if t.ID >= uint32(len(order)) {
		t.Format = ETC1A4 + 1
	} else {
		t.Format = order[t.ID]
	}
	return t, nil
}

func FooterAt(r io.ReaderAt, size int64) (Texture, error) {
	if size > imagelimit.MaxBytes {
		return Texture{}, imagelimit.ErrInputTooLarge
	}
	var b [FooterSize]byte
	if size < int64(len(b)) {
		return Texture{}, io.ErrUnexpectedEOF
	}
	if _, err := r.ReadAt(b[:], size-int64(len(b))); err != nil {
		return Texture{}, err
	}
	return BCLIM(b[:], size)
}

// ReadFooter keeps just the last 40 bytes of a forward-only metadata stream.
func ReadFooter(r io.Reader) (Texture, error) {
	if r == nil {
		return Texture{}, errors.New("missing BCLIM input")
	}
	buf := make([]byte, 32<<10)
	var tail [FooterSize]byte
	var size int64
	for {
		n, err := io.ReadFull(r, buf)
		size += int64(n)
		if size > imagelimit.MaxBytes {
			return Texture{}, imagelimit.ErrInputTooLarge
		}
		if n >= FooterSize {
			copy(tail[:], buf[n-FooterSize:n])
		} else {
			copy(tail[:], tail[n:])
			copy(tail[FooterSize-n:], buf[:n])
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return BCLIM(tail[:], size)
		}
		if err != nil {
			return Texture{}, err
		}
	}
}

type ReadFunc func(int64, int) ([]byte, error)

type Directory struct {
	read        ReadFunc
	Count       int
	Version     uint32
	Start, Size int64
}

func OpenCTPK(read ReadFunc) (*Directory, error) {
	b, err := read(0, 32)
	if err != nil {
		return nil, err
	}
	return parseHeader(b, read)
}

func parseHeader(b []byte, read ReadFunc) (*Directory, error) {
	d := &Directory{read: read, Version: uint32(le.Uint16(b[4:])), Count: int(le.Uint16(b[6:])),
		Start: int64(le.Uint32(b[8:])), Size: int64(le.Uint32(b[12:]))}
	if string(b[:4]) != "CTPK" || d.Count == 0 || d.Start < 32+32*int64(d.Count) || d.Size == 0 {
		return nil, errors.New("invalid CTPK header")
	}
	if d.Start+d.Size > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	return d, nil
}

func (d *Directory) Texture(index int) (Texture, error) {
	if index < 0 || index >= d.Count {
		return Texture{}, fmt.Errorf("CTPK texture %d out of range", index)
	}
	entry := 32 + int64(index)*32
	b, err := d.read(entry, 32)
	if err != nil {
		return Texture{}, err
	}
	t, err := d.descriptor(index, b)
	if err != nil {
		return Texture{}, err
	}
	// An optional descriptor-relative size table includes alignment bytes
	// between levels. Only use it when it accounts for the complete texture.
	if rel := int64(le.Uint32(b[24:])); t.Levels > 1 && rel != 0 {
		pos := entry + rel
		if pos >= 32+32*int64(d.Count) && pos+int64(4*t.Levels) <= d.Start {
			sizes, err := d.read(pos, 4*t.Levels)
			if err != nil {
				return Texture{}, err
			}
			var total int64
			for i := range t.Levels {
				n := le.Uint32(sizes[i*4:])
				t.levelSizes = append(t.levelSizes, n)
				total += int64(n)
			}
			if total != t.Size {
				t.levelSizes = nil
			}
		}
	}
	if pos := int64(le.Uint32(b)); pos != 0 {
		if pos < 32+32*int64(d.Count) || pos >= d.Start {
			return Texture{}, errors.New("invalid CTPK name offset")
		}
		raw, err := d.read(pos, int(min(1024, d.Start-pos)))
		if err != nil {
			return Texture{}, err
		}
		n := bytes.IndexByte(raw, 0)
		if n < 0 {
			return Texture{}, errors.New("unterminated CTPK texture name")
		}
		raw = raw[:n]
		if !utf8.Valid(raw) {
			raw, err = japanese.ShiftJIS.NewDecoder().Bytes(raw)
			if err != nil {
				return Texture{}, err
			}
		}
		t.Name = string(raw)
	}
	return t, nil
}

// FirstCTPK parses the fixed header and first descriptor without following
// offsets to the name or texture data.
func FirstCTPK(b []byte) (Texture, error) {
	if len(b) < 64 {
		return Texture{}, io.ErrUnexpectedEOF
	}
	d, err := parseHeader(b[:32], nil)
	if err != nil {
		return Texture{}, err
	}
	return d.descriptor(0, b[32:64])
}

func (d *Directory) descriptor(index int, b []byte) (Texture, error) {
	off := int64(le.Uint32(b[8:]))
	t := Texture{Index: index, Count: d.Count, Version: d.Version,
		Start: d.Start + off, Size: int64(le.Uint32(b[4:])), ID: le.Uint32(b[12:]),
		Width: int(le.Uint16(b[16:])), Height: int(le.Uint16(b[18:])),
		Levels: max(1, int(b[20])), Type: b[21], Timestamp: le.Uint32(b[28:])}
	t.Format = Format(t.ID)
	if t.Width == 0 || t.Height == 0 || t.Levels > bits.Len(uint(max(t.Width, t.Height))) ||
		t.Size == 0 || off+t.Size > d.Size {
		return Texture{}, fmt.Errorf("invalid CTPK texture %d", index)
	}
	return t, nil
}

type Surface struct {
	Width, Height, Stride int
	Offset                int64
	Format                Format
}

// Level computes byte offsets in wide arithmetic before allocating pixels.
// Layout images can be padded to powers of two or just to complete tiles.
func (t Texture) Level(level int) (Surface, error) {
	if level < 0 || level >= t.Levels {
		return Surface{}, fmt.Errorf("3DS mip level %d out of range", level)
	}
	if t.Format.Bits() == 0 {
		return Surface{}, fmt.Errorf("unsupported 3DS texture format %#x", t.ID)
	}
	if t.Orientation != 0 {
		return Surface{}, fmt.Errorf("unsupported BCLIM orientation %d", t.Orientation)
	}
layouts:
	for _, power := range []bool{true, false} {
		var s Surface
		var size int64
		for i := range t.Levels {
			w, h := max(1, t.Width>>i), max(1, t.Height>>i)
			pw, ph := (w+7)&^7, (h+7)&^7
			if power {
				pw = 1 << bits.Len(uint(pw-1))
				ph = 1 << bits.Len(uint(ph-1))
			}
			if i == level {
				s = Surface{w, h, pw, t.Start + size, t.Format}
			}
			levelSize := int64(pw) * int64(ph) * int64(t.Format.Bits()) / 8
			if t.levelSizes != nil {
				if levelSize > int64(t.levelSizes[i]) {
					continue layouts
				}
				levelSize = int64(t.levelSizes[i])
			}
			size += levelSize
		}
		if size <= t.Size {
			if t.Start != 0 && (t.Type > 2 || t.Type == 0 && t.Size >= 6*size) {
				return Surface{}, errors.New("unsupported CTPK texture type or cubemap")
			}
			return s, nil
		}
	}
	return Surface{}, io.ErrUnexpectedEOF
}

func (t Texture) Fields(s Surface, level int) map[string]any {
	m := map[string]any{
		"width": s.Width, "height": s.Height, "baseWidth": t.Width, "baseHeight": t.Height,
		"version": t.Version, "formatID": t.ID, "pixelFormat": t.Format.String(), "bitCount": t.Format.Bits(),
		"textureCount": t.Count, "textureIndex": t.Index, "mipmapCount": t.Levels, "mipmapLevel": level,
		"byteOrder": "little", "swizzle": Swizzle,
	}
	if t.Start == 0 {
		m["alignment"], m["orientation"] = t.Alignment, t.Orientation
	} else {
		m["textureName"], m["textureType"], m["timestamp"] = t.Name, t.Type, t.Timestamp
	}
	return m
}
