package jpegstream

import (
	"encoding/binary"
	"errors"
)

// MPEntry describes one record in the MP Index IFD. Offset is absolute.
type MPEntry struct {
	Offset, Size           int64
	Attributes             uint32
	Dependent1, Dependent2 uint16
}

var ErrMPIndex = errors.New("invalid JPEG MP index")

// MPIndex reads the TIFF payload after the APP2 MPF identifier. The first
// JPEG starts at zero. Other offsets refer to the TIFF byte order field.
// An MP Attribute IFD alone (common in secondary JPEGs) has no index.
func MPIndex(b []byte, base int64) ([]MPEntry, error) {
	order, off := MPHeader(b)
	if order == nil {
		return nil, nil
	}
	rows, _, err := MPDirectory(b, order, off)
	if err != nil {
		return nil, err
	}
	var count uint32
	var records []byte
	for len(rows) > 0 {
		row := rows[:12]
		rows = rows[12:]
		kind, n, value := order.Uint16(row[2:]), order.Uint32(row[4:]), order.Uint32(row[8:])
		switch order.Uint16(row) {
		case 0xb001:
			if kind != 4 || n != 1 || value == 0 || count != 0 {
				return nil, ErrMPIndex
			}
			count = value
		case 0xb002:
			if kind != 7 || records != nil || n < 16 || n%16 != 0 || uint64(value)+uint64(n) > uint64(len(b)) {
				return nil, ErrMPIndex
			}
			records = b[value : value+n]
		}
	}
	if count != 0 && count != uint32(len(records)/16) {
		return nil, ErrMPIndex
	}
	if len(records) < 32 {
		return nil, nil
	}
	out := make([]MPEntry, len(records)/16)
	for i := range out {
		r := records[i*16:]
		pos := int64(order.Uint32(r[8:]))
		if i == 0 && pos != 0 {
			return nil, ErrMPIndex
		}
		if i != 0 {
			pos += base
		}
		out[i] = MPEntry{Offset: pos, Size: int64(order.Uint32(r[4:])), Attributes: order.Uint32(r), Dependent1: order.Uint16(r[12:]), Dependent2: order.Uint16(r[14:])}
	}
	return out, nil
}

// MPHeader returns the byte order and first directory offset after "MPF\x00".
func MPHeader(b []byte) (binary.ByteOrder, uint32) {
	if len(b) < 8 {
		return nil, 0
	}
	var order binary.ByteOrder
	switch string(b[:4]) {
	case "MM\x00*":
		order = binary.BigEndian
	case "II*\x00":
		order = binary.LittleEndian
	default:
		return nil, 0
	}
	return order, order.Uint32(b[4:])
}

// MPDirectory returns complete 12-byte tag records and the next IFD pointer.
func MPDirectory(b []byte, order binary.ByteOrder, off uint32) ([]byte, uint32, error) {
	if off < 8 || uint64(off)+2 > uint64(len(b)) {
		return nil, 0, ErrMPIndex
	}
	start := off + 2
	end := start + 12*uint32(order.Uint16(b[off:]))
	if end > uint32(len(b)) {
		return nil, 0, ErrMPIndex
	}
	var next uint32
	if end+4 <= uint32(len(b)) {
		next = order.Uint32(b[end:])
	}
	return b[start:end], next, nil
}

// RelocateMPIndex updates only MP Entry sizes and TIFF-relative offsets.
// Callers supply a validated index in its original order, with the updated
// absolute ranges. Reject aliased TIFF data before touching the record table.
func RelocateMPIndex(b []byte, base int64, entries []MPEntry) error {
	order, off := MPHeader(b)
	if order == nil || len(entries) < 2 || entries[0].Offset != 0 {
		return ErrMPIndex
	}
	rows, _, err := MPDirectory(b, order, off)
	if err != nil {
		return err
	}
	var start, end uint64
	for len(rows) > 0 {
		row := rows[:12]
		rows = rows[12:]
		if order.Uint16(row) != 0xb002 {
			continue
		}
		start = uint64(order.Uint32(row[8:]))
		end = start + uint64(len(entries)*16)
		if order.Uint16(row[2:]) != 7 || order.Uint32(row[4:]) != uint32(len(entries)*16) || start < 8 || end > uint64(len(b)) {
			return ErrMPIndex
		}
	}
	if start == 0 {
		return ErrMPIndex
	}
	// The index and optional attribute directory must not share bytes with
	// the table or refer to its data through other out-of-line fields.
	for i := 0; off != 0; i++ {
		rows, next, err := MPDirectory(b, order, off)
		if i >= 2 || err != nil || uint64(off) < end && uint64(off)+uint64(len(rows))+6 > start {
			return ErrMPIndex
		}
		for len(rows) > 0 {
			row := rows[:12]
			rows = rows[12:]
			if order.Uint16(row) == 0xb002 && i == 0 {
				continue
			}
			widths := [...]uint64{0, 1, 1, 2, 4, 8, 1, 1, 2, 4, 8, 4, 8, 4}
			kind := order.Uint16(row[2:])
			if kind == 0 || int(kind) >= len(widths) {
				return ErrMPIndex
			}
			n := widths[kind] * uint64(order.Uint32(row[4:]))
			at := uint64(order.Uint32(row[8:]))
			if n > 4 && at < end && at+n > start {
				return ErrMPIndex
			}
		}
		off = next
	}
	table := b[start:end]
	for i, e := range entries {
		pos := e.Offset
		if i != 0 {
			pos -= base
		}
		if int64(uint32(pos)) != pos || int64(uint32(e.Size)) != e.Size {
			return ErrMPIndex
		}
		row := table[i*16:]
		order.PutUint32(row[4:], uint32(e.Size))
		order.PutUint32(row[8:], uint32(pos))
	}
	return nil
}
