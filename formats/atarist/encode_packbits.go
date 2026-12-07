package atarist

import "context"

// PC stores each scanline plane-major, then compresses independent 40-byte
// chunks. Matching those exact boundaries also matches the Original byte stream.
func packNativePC(ctx context.Context, out, screen []byte, m Mode) ([]byte, error) {
	planar := make([]byte, 32000)
	planeRow := m.Width / 8
	row := planeRow * m.Planes
	for y := 0; y < m.Height; y++ {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		for group := 0; group < m.Width/16; group++ {
			for plane := 0; plane < m.Planes; plane++ {
				from := y*row + (group*m.Planes+plane)*2
				to := y*row + plane*planeRow + group*2
				planar[to], planar[to+1] = screen[from], screen[from+1]
			}
		}
	}
	for pos := 0; pos < len(planar); pos += 40 {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		block := planar[pos : pos+40]
		for at := 0; at < len(block); {
			run := 1
			for at+run < len(block) && block[at+run] == block[at] {
				run++
			}
			if run >= 3 {
				out = append(out, byte(257-run), block[at])
				at += run
				continue
			}
			start := at
			at += run
			for at < len(block) {
				run = 1
				for at+run < len(block) && run < 3 && block[at+run] == block[at] {
					run++
				}
				if run >= 3 {
					break
				}
				at += run
			}
			out = append(out, byte(at-start-1))
			out = append(out, block[start:at]...)
		}
	}
	return out, ctx.Err()
}
