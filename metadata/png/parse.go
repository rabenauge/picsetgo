package png

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"

	"github.com/rabenauge/picsetgo/metadata"
)

const signature = "\x89PNG\r\n\x1a\n"

type textBlock struct {
	start, end, inflated int
	field                metadata.Field
	value                string
}

type document struct {
	width, height int
	color, depth  byte
	text          []textBlock
}

func parse(ctx context.Context, data []byte, readValues bool) (*document, error) {
	if len(data) < 8 || string(data[:8]) != signature {
		return nil, errors.New("png: invalid signature")
	}
	var doc document
	var palette, hasIDAT, endedIDAT bool
	var stored, inflated, imageBytes int
	for pos := 8; pos < len(data); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(data)-pos < 12 {
			return nil, errors.New("png: truncated chunk")
		}
		size := binary.BigEndian.Uint32(data[pos:])
		if size > uint32(len(data)-pos-12) {
			return nil, errors.New("png: invalid chunk length")
		}
		end := pos + int(size) + 12
		kind := string(data[pos+4 : pos+8])
		for i := range len(kind) {
			c := kind[i]
			if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
				return nil, fmt.Errorf("png: invalid chunk type %q", kind)
			}
		}
		crcData := data[pos+4 : end-4]
		var crc uint32
		for len(crcData) > 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			n := min(len(crcData), 64<<10)
			crc = crc32.Update(crc, crc32.IEEETable, crcData[:n])
			crcData = crcData[n:]
		}
		if crc != binary.BigEndian.Uint32(data[end-4:]) {
			return nil, fmt.Errorf("png: %s CRC mismatch", kind)
		}
		payload := data[pos+8 : end-4]
		if pos == 8 && kind != "IHDR" {
			return nil, errors.New("png: missing initial IHDR")
		}
		if kind != "IDAT" && hasIDAT {
			endedIDAT = true
		}
		switch kind {
		case "IHDR":
			if pos != 8 || len(payload) != 13 {
				return nil, errors.New("png: invalid IHDR")
			}
			w, h := binary.BigEndian.Uint32(payload), binary.BigEndian.Uint32(payload[4:])
			if w == 0 || h == 0 || w > math.MaxInt32 || h > math.MaxInt32 {
				return nil, errors.New("png: invalid dimensions")
			}
			doc.width, doc.height = int(w), int(h)
			doc.depth, doc.color = payload[8], payload[9]
			if !validDepth(doc.color, doc.depth) || payload[10] != 0 || payload[11] != 0 || payload[12] > 1 {
				return nil, errors.New("png: invalid IHDR parameters")
			}
		case "PLTE":
			if palette || hasIDAT || doc.color == 0 || doc.color == 4 || size == 0 || size > 768 || size%3 != 0 || (doc.color == 3 && size/3 > 1<<doc.depth) {
				return nil, errors.New("png: invalid PLTE")
			}
			palette = true
		case "IDAT":
			if endedIDAT || (doc.color == 3 && !palette) {
				return nil, errors.New("png: invalid IDAT order")
			}
			hasIDAT = true
			imageBytes += len(payload)
		case "IEND":
			if imageBytes == 0 || size != 0 || end != len(data) {
				return nil, errors.New("png: invalid IEND or trailing data")
			}
			return &doc, nil
		case "tEXt", "zTXt", "iTXt":
			stored += len(payload)
			if stored > maxTextBytes || len(doc.text) >= maxTextChunks {
				return nil, errors.New("png: text exceeds metadata limits")
			}
			t, err := readText(kind, payload, maxTextBytes-inflated, readValues)
			if err != nil {
				return nil, fmt.Errorf("png: %s at offset %d: %w", kind, pos, err)
			}
			inflated += t.inflated
			t.start, t.end = pos, end
			doc.text = append(doc.text, t)
		default:
			if kind[0] < 'a' {
				return nil, fmt.Errorf("png: unknown critical chunk %q", kind)
			}
		}
		pos = end
	}
	return nil, errors.New("png: missing IEND")
}

func validDepth(color, depth byte) bool {
	switch color {
	case 0:
		return depth == 1 || depth == 2 || depth == 4 || depth == 8 || depth == 16
	case 2, 4, 6:
		return depth == 8 || depth == 16
	case 3:
		return depth == 1 || depth == 2 || depth == 4 || depth == 8
	default:
		return false
	}
}
