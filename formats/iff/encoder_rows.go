package iff

// appendByteRunRow compresses one padded plane row. Packets never cross rows.
func appendByteRunRow(dst, row []byte) []byte {
	for pos := 0; pos < len(row); {
		run := 1
		for pos+run < len(row) && run < 128 && row[pos+run] == row[pos] {
			run++
		}
		if run >= 3 {
			dst = append(dst, byte(1-run), row[pos])
			pos += run
			continue
		}
		start := pos
		pos += run
		for pos < len(row) && pos-start < 128 {
			if pos+2 < len(row) && row[pos] == row[pos+1] && row[pos] == row[pos+2] {
				break
			}
			pos++
		}
		dst = append(dst, byte(pos-start-1))
		dst = append(dst, row[start:pos]...)
	}
	return dst
}

func (r *exportRaster) rows(compressed bool, visit func([]byte) error) error {
	row := make([]byte, ((r.width+15)/16)*2)
	packed := make([]byte, 0, len(row)*2)
	storedPlanes := r.planes
	if r.hasMask {
		storedPlanes++
	}
	for y := 0; y < r.height; y++ {
		for plane := 0; plane < storedPlanes; plane++ {
			clear(row)
			for x := 0; x < r.width; x++ {
				pos := y*r.width + x
				set := r.indices[pos]&(1<<plane) != 0
				if plane == r.planes {
					set = r.alpha[pos] != 0
				}
				if set {
					row[x/8] |= 0x80 >> (x % 8)
				}
			}
			data := row
			if compressed {
				packed = appendByteRunRow(packed[:0], row)
				data = packed
			}
			if err := visit(data); err != nil {
				return err
			}
		}
	}
	return nil
}
