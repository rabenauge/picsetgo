package nintex

import (
	"errors"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	GTXMagic = "Gfx2"
	XTXMagic = "DFvN"
)

// GTX and XTX both interleave descriptors and data with optional padding.
// Each descriptor owns the following image block and (GTX only) mip block.
func blocks(r io.Reader, s *io.SectionReader, gtx, headerOnly bool) ([]Texture, error) {
	var buf [156]byte
	h := buf[:16]
	header, descriptor, kind, eof := 36, 120, uint32(2), uint32(5)
	if gtx {
		h = buf[:32]
		header, descriptor, kind, eof = 32, 156, 11, 1
	}
	if _, err := io.ReadFull(r, h); err != nil {
		return nil, err
	}
	version := le.Uint32(h[8:])
	if gtx {
		version = be.Uint32(h[8:])
		if string(h[:4]) != GTXMagic || be.Uint32(h[4:]) != 32 || version != 6 && version != 7 || be.Uint32(h[16:]) != 2 {
			return nil, errHeader
		}
		if version == 6 && be.Uint32(h[12:]) == 0 {
			kind = 10
		}
	} else if string(h[:4]) != XTXMagic || le.Uint32(h[4:]) != 16 || version != 1 {
		return nil, errHeader
	}
	pos := int64(len(h))
	skip := func(n int64) error {
		if n < 0 || n > imagelimit.MaxBytes-pos {
			return imagelimit.ErrInputTooLarge
		}
		pos += n
		if s != nil {
			if pos > s.Size() {
				return io.ErrUnexpectedEOF
			}
			_, err := s.Seek(pos, io.SeekStart)
			return err
		}
		_, err := io.CopyN(io.Discard, r, n)
		return err
	}
	var textures []Texture
	var pending uint32
	var t Texture
	for count := 0; ; count++ {
		if count >= 1<<18 {
			return nil, errors.New("too many texture blocks")
		}
		b := buf[:header]
		if _, err := io.ReadFull(r, b); err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		pos += int64(header)
		var id uint32
		var size int64
		if gtx {
			if string(b[:4]) != "BLK{" || be.Uint32(b[4:]) != 32 {
				return nil, errHeader
			}
			id, size = be.Uint32(b[16:]), int64(be.Uint32(b[20:]))
		} else {
			off := int64(le.Uint64(b[16:]))
			if string(b[:4]) != "HBvN" || le.Uint32(b[4:]) != 36 || off < 36 {
				return nil, errHeader
			}
			id, size = le.Uint32(b[24:]), int64(le.Uint64(b[8:]))
			if err := skip(off - 36); err != nil {
				return nil, err
			}
		}
		if size < 0 || size > imagelimit.MaxBytes-pos {
			return nil, errHeader
		}
		switch {
		case id == kind:
			if pending != 0 || size < int64(descriptor) || len(textures) >= 65535 {
				return nil, errHeader
			}
			if _, err := io.ReadFull(r, buf[:descriptor]); err != nil {
				return nil, err
			}
			pos += int64(descriptor)
			size -= int64(descriptor)
			var err error
			if gtx {
				t, err = surfaceGTX(buf[:])
			} else {
				t, err = surfaceXTX(buf[:descriptor])
			}
			if err != nil {
				return nil, err
			}
			t.Version = version
			if headerOnly {
				return []Texture{t}, nil
			}
			pending = kind + 1
		case id == kind+1 || gtx && id == kind+2:
			if id != pending {
				return nil, errHeader
			}
			levels := t.Levels
			if gtx {
				if id == kind+1 {
					levels = levels[:1]
				} else {
					levels = levels[1:]
				}
			}
			for i, span := range levels {
				if span.Size <= 0 || span.Start < 0 || span.Start > size-span.Size {
					return nil, errHeader
				}
				levels[i].Start += pos
			}
			if gtx && id == kind+1 && len(t.Levels) > 1 {
				pending++
			} else {
				textures = append(textures, t)
				pending = 0
			}
		}
		if err := skip(size); err != nil {
			return nil, err
		}
		if id == eof {
			break
		}
	}
	if pending != 0 || len(textures) == 0 {
		return nil, errors.New("incomplete texture blocks")
	}
	return textures, nil
}

func surfaceGTX(h []byte) (Texture, error) {
	u := func(i int) uint32 { return be.Uint32(h[i:]) }
	t := Texture{Width: int(u(4)), Height: int(u(8)), ID: u(20), Mode: u(48), Swizzle: u(52), Alignment: u(56), Pitch: u(60)}
	if u(0) != 1 || u(12) != 1 || u(24) != 0 || u(28)&4 != 0 || t.Pitch == 0 || t.Pitch > imagelimit.MaxBytes {
		return t, errors.New("expected a 2D color GTX surface")
	}
	if err := t.initLevels(u(16), 14); err != nil {
		return t, err
	}
	t.Format = gx2Formats[t.ID]
	copy(t.Channels[:], h[132:136])
	// GX2 uses RGBA, zero, one. Convert to the common zero, one, RGBA order.
	for i, c := range t.Channels {
		if c > 5 {
			return t, errors.New("invalid GTX channel selector")
		}
		t.Channels[i] = (c + 2) % 6
	}
	t.Levels[0].Size = int64(u(32))
	// Only the first mip offset includes the base image size.
	end := int64(u(40))
	for i := len(t.Levels) - 1; i >= 1; i-- {
		start := int64(u(64 + 4*(i-1)))
		if i == 1 {
			start -= t.Levels[0].Size
		}
		t.Levels[i] = Span{start, end - start}
		end = start
	}
	return t, nil
}

func surfaceXTX(h []byte) (Texture, error) {
	u := func(i int) uint32 { return le.Uint32(h[i:]) }
	t := Texture{Width: int(u(12)), Height: int(u(16)), ID: u(28), Alignment: u(8), Mode: u(108) & 7, Channels: rgba, LittleEndian: true}
	if u(20) != 1 || u(24) != 1 || t.Mode > 5 {
		return t, errors.New("unsupported XTX target or block height")
	}
	if err := t.initLevels(u(32), 17); err != nil {
		return t, err
	}
	t.Format = nvnFormat(t.ID)
	if t.ID == 0x41 || t.ID == 0x45 {
		t.Channels[3] = 1
	}
	if t.ID == 1 {
		t.Channels = luminance
	}
	if t.ID == 13 {
		t.Channels = lumAlpha
	}
	end := int64(le.Uint64(h))
	if end <= 0 || end > imagelimit.MaxBytes || u(36) != 0 && int64(u(36)) != end {
		return t, errHeader
	}
	for i := len(t.Levels) - 1; i >= 0; i-- {
		start := int64(u(40 + 4*i))
		t.Levels[i] = Span{start, end - start}
		end = start
	}
	return t, nil
}
