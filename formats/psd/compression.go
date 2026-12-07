// Copyright (c) 2026, go-images. See docs/licenses/go-images-psd-LICENSE.
// PackBits packet decoding adapted from github.com/go-images/psd v0.1.0.
package psd

import (
	"bufio"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// readPlanes consumes the entire saved composite. The caller has validated
// dimensions, channel count, inflated size and the combined working set.
func readPlanes(r io.Reader, h header, compression int, keep int) ([][]byte, error) {
	if compression < 0 || compression > 3 || (compression == 3 && h.depth == 1) {
		return nil, fmt.Errorf("psd: unsupported compression %d for depth %d", compression, h.depth)
	}
	rowBytes := (h.width*h.depth + 7) / 8
	planeBytes := rowBytes * h.height
	// A shared buffered reader preserves bytes read ahead by flate when the
	// writer emits a separate zlib stream for each channel.
	var src *bufio.Reader
	stream := r
	if compression != 0 {
		src = bufio.NewReader(r)
		stream = src
	}
	var counts []byte
	countBytes := 2
	if h.version == 2 {
		countBytes = 4
	}
	if compression == 1 {
		tableBytes := countBytes * h.channels * h.height
		if c, ok := r.(*cursor); ok && int64(tableBytes) > c.remaining() {
			return nil, io.ErrUnexpectedEOF
		}
		counts = make([]byte, tableBytes)
		if _, err := io.ReadFull(src, counts); err != nil {
			return nil, err
		}
		if c, ok := r.(*cursor); ok && c.knownSize {
			var total int64
			for i := 0; i < len(counts); i += countBytes {
				total += int64(rowCount(counts[i:], countBytes))
			}
			if total != int64(src.Buffered())+c.remaining() {
				return nil, errors.New("psd: PackBits lengths disagree with composite size")
			}
		}
	}
	var z io.ReadCloser
	if compression >= 2 {
		var err error
		z, err = zlib.NewReader(src)
		if err != nil {
			return nil, fmt.Errorf("psd: opening composite ZIP: %w", err)
		}
		defer z.Close()
	}
	var scratch []byte
	if keep < h.channels || compression == 3 && h.depth == 32 {
		scratch = make([]byte, rowBytes)
	}
	planes := make([][]byte, keep)
	for c := 0; c < h.channels; c++ {
		var plane []byte
		if c < keep {
			plane = make([]byte, planeBytes)
			planes[c] = plane
		}
		for y := 0; y < h.height; y++ {
			if h.ctx != nil {
				if err := h.ctx.Err(); err != nil {
					return nil, err
				}
			}
			row := scratch
			if plane != nil {
				row = plane[y*rowBytes : (y+1)*rowBytes]
			}
			var err error
			switch compression {
			case 0:
				_, err = io.ReadFull(r, row)
			case 1:
				count := rowCount(counts, countBytes)
				counts = counts[countBytes:]
				err = unpackRow(src, count, row)
			case 2, 3:
				_, err = io.ReadFull(z, row)
				if err == io.EOF && c > 0 && y == 0 {
					// Only a plane boundary can start another zlib member.
					// ReadFull returns UnexpectedEOF for a partial row.
					err = z.(zlib.Resetter).Reset(src, nil)
					if err == nil {
						_, err = io.ReadFull(z, row)
					}
				}
				if err == nil && compression == 3 && plane != nil {
					undoRowPrediction(row, scratch, h.depth)
				}
			}
			if err != nil {
				return nil, fmt.Errorf("psd: channel %d row %d: %w", c, y, err)
			}
		}
	}
	if z != nil {
		// Read to the checksum, and reject expansion beyond the declared
		// raster after probing just one additional decompressed byte.
		var extra [1]byte
		n, err := io.ReadFull(z, extra[:])
		if n != 0 {
			return nil, errors.New("psd: ZIP expands beyond declared raster")
		}
		if err != io.EOF {
			return nil, fmt.Errorf("psd: composite ZIP trailer: %w", err)
		}
	}
	var tail [1]byte
	if _, err := io.ReadFull(stream, tail[:]); err != io.EOF {
		if err == nil {
			return nil, errors.New("psd: unexpected bytes after composite")
		}
		return nil, err
	}
	return planes, nil
}

func rowCount(table []byte, countBytes int) uint32 {
	if countBytes == 4 {
		return binary.BigEndian.Uint32(table)
	}
	return uint32(binary.BigEndian.Uint16(table))
}

// PackBits permits no-ops before, within and after a scanline. Decode from the
// bounded input row directly, without allocating from an untrusted PSB count.
func unpackRow(src *bufio.Reader, remaining uint32, dst []byte) error {
	if remaining > imagelimit.MaxBytes {
		return imagelimit.ErrInputTooLarge
	}
	for remaining > 0 {
		control, err := src.ReadByte()
		if err != nil {
			return err
		}
		remaining--
		n := int(int8(control))
		switch {
		case n == -128:
			continue
		case n >= 0:
			count := n + 1
			if uint32(count) > remaining || count > len(dst) {
				return errors.New("psd: PackBits literal exceeds scanline")
			}
			if _, err := io.ReadFull(src, dst[:count]); err != nil {
				return err
			}
			remaining -= uint32(count)
			dst = dst[count:]
		default:
			count := 1 - n
			if remaining == 0 || count > len(dst) {
				return errors.New("psd: PackBits repeat exceeds scanline")
			}
			b, err := src.ReadByte()
			if err != nil {
				return err
			}
			for i := range count {
				dst[i] = b
			}
			remaining--
			dst = dst[count:]
		}
	}
	if len(dst) != 0 {
		return errors.New("psd: PackBits row is too short")
	}
	return nil
}

func undoRowPrediction(row, scratch []byte, depth int) {
	if depth == 16 {
		var sample uint16
		for i := 0; i < len(row); i += 2 {
			sample += binary.BigEndian.Uint16(row[i:])
			binary.BigEndian.PutUint16(row[i:], sample)
		}
		return
	}
	if depth == 8 {
		var sample byte
		for i, delta := range row {
			sample += delta
			row[i] = sample
		}
		return
	}
	// The delta chain spans all four byte planes of a 32-bit row. Restore
	// the original big-endian IEEE-754 byte pattern without arithmetic on
	// the floats (signed zeros and NaN payloads are meaningful).
	var sample byte
	for i, delta := range row {
		sample += delta
		scratch[i] = sample
	}
	width := len(row) / 4
	for x := range width {
		row[4*x] = scratch[x]
		row[4*x+1] = scratch[width+x]
		row[4*x+2] = scratch[2*width+x]
		row[4*x+3] = scratch[3*width+x]
	}
}
