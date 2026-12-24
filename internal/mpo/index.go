// Package mpo locates JPEG views in a CIPA Multi-Picture Format container.
package mpo

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo/internal/exiforient"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/jpegstream"
	"github.com/rabenauge/picsetgo/internal/ultrahdr"
	"github.com/rabenauge/picsetgo/metadata"
)

var ErrNotMPO = errors.New("no multi-picture JPEG index")

// Directory uses only header segments. Gain-map JPEGs also use MPF, but
// their auxiliary image belongs to the JPEG decoder.
func Directory(ctx context.Context, r io.ReaderAt, size int64) ([]jpegstream.MPEntry, error) {
	if size > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	entries, gain, err := header(ctx, r, size, true)
	if gain {
		return nil, ErrNotMPO
	}
	if err != nil {
		return nil, err
	}
	if len(entries) < 2 {
		return nil, ErrNotMPO
	}
	// Validate ranges in file order while preserving MP index order for callers.
	sorted := slices.Clone(entries[1:])
	slices.SortFunc(sorted, func(a, b jpegstream.MPEntry) int { return cmp.Compare(a.Offset, b.Offset) })
	end := max(4, entries[0].Size)
	for _, e := range sorted {
		if e.Offset < end || e.Size < 4 || e.Offset+e.Size > size || e.Attributes&0x07000000 != 0 {
			return nil, jpegstream.ErrMPIndex
		}
		end = e.Offset + e.Size
		_, gain, err := header(ctx, io.NewSectionReader(r, e.Offset, e.Size), e.Size, false)
		if gain {
			return nil, ErrNotMPO
		}
		if err != nil {
			return nil, err
		}
	}
	// Gain map containers may omit the primary size. Check it only after
	// inspecting the auxiliary JPEGs for Ultra HDR markers.
	if entries[0].Size < 4 || entries[0].Attributes&0x07000000 != 0 {
		return nil, jpegstream.ErrMPIndex
	}
	return entries, nil
}

// Skip compressed scans and unrelated metadata, even on large files.
func header(ctx context.Context, r io.ReaderAt, size int64, primary bool) ([]jpegstream.MPEntry, bool, error) {
	var buf [4]byte
	if size < 2 {
		return nil, false, nil
	}
	if _, err := r.ReadAt(buf[:2], 0); err != nil {
		return nil, false, err
	}
	if buf[0] != 0xff || buf[1] != 0xd8 {
		if primary {
			return nil, false, nil
		}
		return nil, false, jpegstream.ErrMPIndex
	}
	var entries []jpegstream.MPEntry
	for pos, count := int64(2), 0; pos+4 <= size && count < 16384; count++ {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		if _, err := r.ReadAt(buf[:], pos); err != nil {
			return nil, false, err
		}
		id := buf[1]
		if buf[0] != 0xff || id == 0xda || id == 0xd9 {
			break
		}
		if id == 0xff {
			pos++
			continue
		}
		if id == 1 || id >= 0xd0 && id <= 0xd7 {
			pos += 2
			continue
		}
		n := int64(binary.BigEndian.Uint16(buf[2:]))
		if n < 2 || pos+2+n > size {
			break
		}
		start := pos + 4
		pos += 2 + n
		if (id != 0xe1 && id != 0xe2) || n < 6 {
			continue
		}
		if _, err := r.ReadAt(buf[:], start); err != nil {
			return nil, false, err
		}
		prefix := string(buf[:])
		if !(id == 0xe1 && prefix == "http" || id == 0xe2 && (prefix == "urn:" || primary && prefix == "MPF\x00")) {
			continue
		}
		payload := make([]byte, n-2)
		if _, err := r.ReadAt(payload, start); err != nil {
			return nil, false, err
		}
		if id == 0xe1 && bytes.Contains(payload, []byte(ultrahdr.GainNS)) || id == 0xe2 && bytes.HasPrefix(payload, []byte(ultrahdr.ISOHeader)) {
			return nil, true, nil
		}
		if prefix == "MPF\x00" {
			index, err := jpegstream.MPIndex(payload[4:], start+4)
			if err != nil {
				return nil, false, err
			}
			if len(index) > 0 {
				if entries != nil {
					return nil, false, jpegstream.ErrMPIndex
				}
				entries = index
			}
		}
	}
	return entries, false, nil
}

func Index(data []byte) ([]jpegstream.MPEntry, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	// Skip ReaderAt probing on ordinary JPEGs without an MPF segment.
	for id, payload := range exiforient.JPEGSegments(data) {
		if id == 0xe2 && bytes.HasPrefix(payload, []byte("MPF\x00")) {
			return Directory(context.Background(), bytes.NewReader(data), int64(len(data)))
		}
	}
	return nil, ErrNotMPO
}

func Image(e jpegstream.MPEntry) metadata.MPImage {
	return metadata.MPImage{
		Offset: e.Offset, Size: e.Size, Type: e.Attributes & 0xffffff,
		Representative:  e.Attributes&0x20000000 != 0,
		DependentParent: e.Attributes&0x80000000 != 0,
		DependentChild:  e.Attributes&0x40000000 != 0,
		DependentImage1: e.Dependent1, DependentImage2: e.Dependent2,
	}
}

func Name(e jpegstream.MPEntry) string {
	switch typ := e.Attributes & 0xffffff; typ {
	case 0:
		return "Undefined"
	case 0x010001, 0x010002, 0x010003, 0x010004, 0x010005:
		return "Large thumbnail"
	case 0x020001:
		return "Panorama"
	case 0x020002:
		return "Disparity"
	case 0x020003:
		return "Multi-angle"
	case 0x030000:
		return "Baseline primary"
	default:
		return fmt.Sprintf("MP type 0x%06x", typ)
	}
}
