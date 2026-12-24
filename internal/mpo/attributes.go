package mpo

import (
	"bytes"

	"github.com/rabenauge/picsetgo/internal/jpegstream"
	"github.com/rabenauge/picsetgo/metadata"
)

// ReadAttributes reads the optional MP Attribute IFD. It follows the MP
// Index IFD in the primary JPEG and stands alone in subsequent JPEGs.
// Unknown or invalid values stay available in the original APP2 block.
func ReadAttributes(m *metadata.MPImage, payload []byte) {
	b, ok := bytes.CutPrefix(payload, []byte("MPF\x00"))
	if !ok {
		return
	}
	order, off := jpegstream.MPHeader(b)
	if order == nil {
		return
	}
	for range 2 {
		rows, next, err := jpegstream.MPDirectory(b, order, off)
		if err != nil {
			return
		}
		for len(rows) > 0 {
			row := rows[:12]
			rows = rows[12:]
			if order.Uint32(row[4:]) != 1 {
				continue
			}
			tag, kind, v := order.Uint16(row), order.Uint16(row[2:]), order.Uint32(row[8:])
			if kind == 4 {
				switch tag {
				case 0xb101:
					m.IndividualImageNumber = new(v)
				case 0xb204:
					m.BaseViewpointNumber = new(v)
				}
				continue
			}
			if (kind != 5 && kind != 10) || uint64(v)+8 > uint64(len(b)) {
				continue
			}
			n, d := order.Uint32(b[v:]), order.Uint32(b[v+4:])
			if d == 0 {
				continue
			}
			f := float64(n) / float64(d)
			if kind == 10 {
				f = float64(int32(n)) / float64(int32(d))
			}
			switch tag {
			case 0xb205:
				m.ConvergenceAngle = &f
			case 0xb206:
				m.BaselineLength = &f
			case 0xb207:
				m.VerticalDivergence = &f
			}
		}
		if next == 0 || next == off {
			return
		}
		off = next
	}
}
