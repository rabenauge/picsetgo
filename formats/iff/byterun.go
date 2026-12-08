package iff

import (
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo"
)

type byteRun1 struct {
	encoded  []byte
	literal  []byte
	repeat   int
	value    byte
	written  int
	expected int
}

func decodeByteRunILBM(p *parsed, format string, layout planarLayout) (*picsetgo.Image, error) {
	// Accept unpadded plane rows only when all packets fit those rows and
	// the whole BODY matches.
	rowBytes := (int(p.head.W) + 7) / 8
	rows := int(p.head.H) * (layout.planes + layout.maskPlanes)
	if rowBytes < layout.rowBytes && hasByteAlignedPlaneRows(p.body, rowBytes, rows) {
		p.warnings = append(p.warnings, fmt.Sprintf("ILBM BODY omits the padding byte at the end of each bitplane row; decoded %d bytes per row (expected %d)", rowBytes, layout.rowBytes))
		layout.rowBytes = rowBytes
		layout.stride = rowBytes * (layout.planes + layout.maskPlanes)
		layout.size = rowBytes * rows
	}
	rle := byteRun1{encoded: p.body, expected: layout.size}
	if err := rle.checkLength(); err != nil {
		return nil, err
	}
	img, err := renderPlanarRows(p, format, layout.rowBytes, layout.planes, rle.rows(layout.stride))
	if err == nil {
		img.Warnings = rle.appendWarnings(img.Warnings)
	}
	return img, err
}

func hasByteAlignedPlaneRows(body []byte, rowBytes, rows int) bool {
	rle := byteRun1{encoded: body, expected: rowBytes * rows}
	for range rows {
		if err := rle.expand(nil, rowBytes); err != nil || len(rle.literal) != 0 || rle.repeat != 0 {
			return false
		}
	}
	for len(rle.encoded) > 0 && rle.encoded[0] == 0x80 {
		rle.encoded = rle.encoded[1:]
	}
	// Some files include the zero IFF alignment byte in the BODY size.
	return len(rle.encoded) == 0 ||
		len(rle.encoded) == 1 && rle.encoded[0] == 0 && len(body)%2 == 0
}

// Called after the full raster has been read; 0x80 is a legal ByteRun1 no-op.
func (r *byteRun1) appendWarnings(warnings []string) []string {
	if extra := len(r.literal) + r.repeat; extra != 0 {
		warnings = append(warnings, fmt.Sprintf("IFF final ByteRun1 packet expands %d bytes beyond the raster; discarded the excess", extra))
	}
	tail := r.encoded
	for len(tail) > 0 && tail[0] == 0x80 {
		tail = tail[1:]
	}
	if len(tail) == 1 {
		warnings = append(warnings, "IFF compressed bitmap chunk contains one extra byte after the complete raster; ignored it")
	} else if len(tail) > 1 {
		warnings = append(warnings, fmt.Sprintf("IFF compressed bitmap chunk contains %d trailing bytes after the complete raster; ignored them", len(tail)))
	}
	return warnings
}

func (r *byteRun1) checkLength() error {
	// A nonempty packet needs at least two bytes for at most 128 output bytes.
	// Diagnose impossible lengths before allocating the image.
	if len(r.encoded)/2 < (r.expected+127)/128 {
		return r.expand(nil, r.expected)
	}
	return nil
}

func (r *byteRun1) rows(stride int) bitmapRows {
	row := make([]byte, stride)
	return func(int) ([]byte, error) { return row, r.expand(row, len(row)) }
}

func (r *byteRun1) unpack() ([]byte, error) {
	out := make([]byte, r.expected)
	if err := r.expand(out, len(out)); err != nil {
		return nil, err
	}
	return out, nil
}

// expand carries a literal or repeat packet across output spans. A nil
// destination validates packet lengths without storing the expanded bytes.
func (r *byteRun1) expand(dst []byte, size int) error {
	// Keep the packet cursor on the stack to avoid a GC write barrier on
	// each advance through the input. Save it once for the next span.
	cursor := *r
	defer func() { *r = cursor }()

	for pos := 0; pos < size; {
		switch {
		case len(cursor.literal) != 0:
			count := min(size-pos, len(cursor.literal))
			if dst != nil {
				copy(dst[pos:pos+count], cursor.literal[:count])
			}
			cursor.literal = cursor.literal[count:]
			pos += count
		case cursor.repeat != 0:
			count := min(size-pos, cursor.repeat)
			if dst != nil {
				run := dst[pos : pos+count]
				value := cursor.value
				for i := range run {
					run[i] = value
				}
			}
			cursor.repeat -= count
			pos += count
		case len(cursor.encoded) == 0:
			return fmt.Errorf("ByteRun1 output too short: got %d, need %d", cursor.written+pos, cursor.expected)
		default:
			control := int(int8(cursor.encoded[0]))
			cursor.encoded = cursor.encoded[1:]
			switch {
			case control >= 0:
				count := control + 1
				if count > len(cursor.encoded) {
					return errors.New("ByteRun1 literal overruns input")
				}
				cursor.literal, cursor.encoded = cursor.encoded[:count], cursor.encoded[count:]
			case control > -128:
				if len(cursor.encoded) == 0 {
					return errors.New("ByteRun1 repeat missing byte")
				}
				cursor.repeat, cursor.value = 1-control, cursor.encoded[0]
				cursor.encoded = cursor.encoded[1:]
			}
		}
	}
	cursor.written += size
	return nil
}
