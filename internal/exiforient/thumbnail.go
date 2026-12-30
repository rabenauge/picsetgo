package exiforient

import "encoding/binary"

// ThumbnailJPEG returns the borrowed IFD1 JPEG range of a TIFF packet.
func ThumbnailJPEG(b []byte) ([]byte, int) {
	if len(b) < 8 {
		return nil, 0
	}
	var order binary.ByteOrder
	switch string(b[:4]) {
	case "II\x2a\x00":
		order = binary.LittleEndian
	case "MM\x00\x2a":
		order = binary.BigEndian
	default:
		return nil, 0
	}
	off := order.Uint32(b[4:])
	for i := range 2 {
		if off < 8 || off > uint32(len(b)-6) {
			return nil, 0
		}
		count := uint32(order.Uint16(b[off:]))
		end := off + 2 + count*12
		if end > uint32(len(b)-4) {
			return nil, 0
		}
		if i == 0 {
			off = order.Uint32(b[end:])
			continue
		}
		var start, size uint32
		for j := off + 2; j < end; j += 12 {
			row := b[j:]
			if order.Uint16(row[2:]) != 4 || order.Uint32(row[4:]) != 1 {
				continue
			}
			switch order.Uint16(row) {
			case 513:
				start = order.Uint32(row[8:])
			case 514:
				size = order.Uint32(row[8:])
			}
		}
		if start >= 8 && uint64(start)+uint64(size) <= uint64(len(b)) {
			return b[start : start+size], int(start)
		}
	}
	return nil, 0
}
