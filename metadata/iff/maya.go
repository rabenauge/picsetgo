package iff

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// MayaAdapter reads Maya FOR4 CIMG metadata. Its four-byte chunk alignment
// and tile header differ from the EA IFF bitmap layouts.
type MayaAdapter struct{}

func (MayaAdapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "mayaiff", CanRead: true, SupportsRawMetadata: true, SupportedStandards: []string{"Maya IFF"}}.Describe()
}

func (MayaAdapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if src == nil {
		return nil, errors.New("mayaiff: missing input")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	section, err := imagelimit.InputSection(src)
	if err != nil {
		return nil, err
	}
	if section != nil {
		src = section
	}
	r := streamio.WithContext(ctx, src)
	var header [12]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	be := binary.BigEndian
	size := int64(be.Uint32(header[4:])) + 8
	if string(header[:4]) != "FOR4" || string(header[8:]) != "CIMG" || size < 12 || size > imagelimit.MaxBytes || section != nil && size != section.Size() {
		return nil, errors.New("mayaiff: invalid FOR4 CIMG header")
	}
	m := &metadata.Metadata{Format: "mayaiff", Variant: "CIMG", Technical: &metadata.TechnicalMetadata{ByteOrder: "big", FileSize: size}}
	remaining := int64(16 << 20)
	for off, count := int64(12), 0; off < size; count++ {
		if size-off < 8 || count >= maxChunks {
			return nil, errors.New("mayaiff: invalid chunk count or offset")
		}
		if _, err := io.ReadFull(r, header[:8]); err != nil {
			return nil, err
		}
		id := string(header[:4])
		n := int64(be.Uint32(header[4:]))
		padded := (n + 3) &^ 3
		off += 8 + padded
		if off > size {
			return nil, fmt.Errorf("mayaiff: truncated %q", id)
		}
		switch id {
		case "TBHD", "VERS", "HIST", "CLPZ", "ESXY":
			if n > remaining {
				return nil, errors.New("mayaiff: metadata exceeds 16 MiB")
			}
			remaining -= n
			b := make([]byte, n)
			if _, err := io.ReadFull(r, b); err != nil {
				return nil, err
			}
			if id == "TBHD" {
				if err := readMayaHeader(m, b); err != nil {
					return nil, err
				}
			}
			m.Native = append(m.Native, metadata.NativeBlock{Standard: "Maya IFF", Name: id, Data: b})
			padded -= n
		case "FOR4":
			if n < 4 || m.Width == 0 {
				return nil, errors.New("mayaiff: malformed group or missing TBHD before tiles")
			}
		}
		if section != nil {
			if _, err := section.Seek(padded, io.SeekCurrent); err != nil {
				return nil, err
			}
		} else if _, err := io.CopyN(io.Discard, r, padded); err != nil {
			return nil, err
		}
	}
	if m.Width == 0 {
		return nil, errors.New("mayaiff: missing TBHD")
	}
	if _, err := io.ReadFull(r, header[:1]); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("mayaiff: trailing data")
	}
	return m.WithDetails(), ctx.Err()
}

func readMayaHeader(m *metadata.Metadata, b []byte) error {
	be := binary.BigEndian
	if m.Width != 0 || len(b) != 24 && len(b) != 32 {
		return errors.New("mayaiff: invalid or duplicate TBHD")
	}
	m.Width, m.Height = int(int32(be.Uint32(b))), int(int32(be.Uint32(b[4:])))
	if m.Width <= 0 || m.Height <= 0 {
		return errors.New("mayaiff: invalid dimensions")
	}
	t := m.Technical
	flags := be.Uint32(b[12:])
	if flags&1 != 0 {
		channels := 3
		t.HasAlpha = new(flags&2 != 0)
		t.ColorModel = "RGB"
		if *t.HasAlpha {
			channels++
			t.ColorModel = "RGBA"
		}
		if depth := be.Uint16(b[16:]); depth <= 1 {
			t.SetChannels(channels, 8<<depth)
		}
	}
	t.Compression = map[uint32]string{0: "None", 1: "RLE"}[be.Uint32(b[20:])]

	return nil
}
