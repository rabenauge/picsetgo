package jpeg2000

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	jp2 "github.com/rabenauge/picsetgo/internal/jpeg2000"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const maxBoxes = 1 << 16

type box struct {
	kind         string
	raw, payload []byte
}

type document struct {
	boxes       []box
	firstImage  int
	offsetBoxes bool
}

func parseDocument(ctx context.Context, data []byte) (*document, error) {
	if !bytes.HasPrefix(data, []byte(jp2.JP2Signature)) {
		return nil, fmt.Errorf("%w: expected a JP2 container", metadata.ErrUnsupported)
	}
	d := &document{firstImage: -1}
	sawHeader := false
	for remaining := data[len(jp2.JP2Signature):]; len(remaining) > 0; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(d.boxes) >= maxBoxes {
			return nil, fmt.Errorf("%w: too many JP2 boxes", metadata.ErrUnsupported)
		}
		kind, payload, tail, err := jp2.ReadBox(remaining)
		if err != nil {
			return nil, fmt.Errorf("JP2 box: %w", err)
		}
		if len(d.boxes) == 0 {
			if kind != "ftyp" || !jp2Brand(payload) {
				return nil, fmt.Errorf("%w: JP2 file type box or brand", metadata.ErrUnsupported)
			}
			for brand := range slices.Chunk(payload[8:], 4) {
				switch string(brand) {
				case "jpx ", "jpxb", "jpm ", "jpip", "ffsc":
					d.offsetBoxes = true
				}
			}
		} else if kind == "ftyp" || kind == "jP  " {
			return nil, fmt.Errorf("JP2: duplicate %s box", kind)
		}
		switch kind {
		case "jp2h":
			if sawHeader {
				return nil, fmt.Errorf("JP2: duplicate image header box")
			}
			sawHeader = true
		case "jp2c":
			if !sawHeader {
				return nil, fmt.Errorf("JP2: image header must precede the codestream")
			}
			if d.firstImage < 0 {
				d.firstImage = len(d.boxes)
			}
		case "rreq", "jpch", "jplh", "ftbl", "dtbl", "cref", "chck", "meta", "gprt", "cidx", "fidx", "iptr", "prxy":
			d.offsetBoxes = true
		}
		d.boxes = append(d.boxes, box{kind: kind, payload: payload, raw: remaining[:len(remaining)-len(tail)]})
		remaining = tail
	}
	if d.firstImage < 0 {
		return nil, fmt.Errorf("JP2: missing codestream box")
	}
	return d, nil
}

func jp2Brand(payload []byte) bool {
	if len(payload) < 12 || len(payload)%4 != 0 || string(payload[:4]) != "jp2 " {
		return false
	}
	for compatible := range slices.Chunk(payload[8:], 4) {
		if string(compatible) == "jp2 " {
			return true
		}
	}
	return false
}

func (d *document) readHeader(ctx context.Context) (codestreamHeader, [][]byte, error) {
	h, err := readSIZ(bytes.NewReader(d.boxes[d.firstImage].payload))
	if err != nil {
		return h, nil, err
	}
	for _, b := range d.boxes[:d.firstImage] {
		if b.kind == "jp2h" {
			icc, err := h.parseJP2Header(ctx, b.payload)
			return h, icc, err
		}
	}
	return h, nil, fmt.Errorf("JP2: missing image header box")
}

func (h *codestreamHeader) parseJP2Header(ctx context.Context, data []byte) ([][]byte, error) {
	kind, ihdr, tail, err := readHeaderBox(data)
	if err != nil {
		return nil, err
	}
	if kind != "ihdr" || len(ihdr) != 14 || ihdr[11] != 7 {
		return nil, fmt.Errorf("JP2: invalid image header")
	}
	if be.Uint32(ihdr) != h.height || be.Uint32(ihdr[4:]) != h.width ||
		int(be.Uint16(ihdr[8:])) != h.details.Components {
		return nil, fmt.Errorf("JP2: image header does not match SIZ")
	}
	bpc := ihdr[10]
	var profiles [][]byte
	var precisions []byte
	for n := 0; len(tail) != 0; n++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if n >= maxBoxes {
			return nil, fmt.Errorf("%w: too many JP2 header boxes", metadata.ErrUnsupported)
		}
		var payload []byte
		kind, payload, tail, err = readHeaderBox(tail)
		if err != nil {
			return nil, err
		}
		switch kind {
		case "ihdr":
			return nil, fmt.Errorf("JP2: repeated image header")
		case "bpcc":
			if bpc != 0xff || precisions != nil || len(payload) != h.details.Components {
				return nil, fmt.Errorf("JP2: invalid bits per component box")
			}
			precisions = payload
		case "colr":
			if len(payload) < 3 {
				return nil, fmt.Errorf("JP2: short color specification box")
			}
			switch payload[0] {
			case 1:
				if len(payload) != 7 {
					return nil, fmt.Errorf("JP2: invalid enumerated color space")
				}
				h.details.ColorSpaces = append(h.details.ColorSpaces, be.Uint32(payload[3:]))
			case 2, 3:
				if len(payload) <= 3 {
					return nil, fmt.Errorf("JP2: missing embedded ICC profile")
				}
				profiles = append(profiles, payload[3:])
			}
		}
	}
	if bpc == 0xff {
		if !bytes.Equal(precisions, h.componentInfo) {
			return nil, fmt.Errorf("JP2: component precision does not match SIZ")
		}
	} else {
		for _, raw := range h.componentInfo {
			if bpc != raw {
				return nil, fmt.Errorf("JP2: image precision does not match SIZ")
			}
		}
	}
	return profiles, nil
}

func readHeaderBox(data []byte) (string, []byte, []byte, error) {
	if len(data) >= 4 && be.Uint32(data) == 0 {
		return "", nil, nil, fmt.Errorf("JP2: an EOF-sized box cannot be inside the image header")
	}
	return jp2.ReadBox(data)
}

func encodeUUID(id string, payload []byte) []byte {
	header := append(be.AppendUint32(nil, uint32(8+len(id)+len(payload))), "uuid"...)
	return append(append(header, id...), payload...)
}

func (d *document) write(ctx context.Context, dst io.Writer, edits map[int][]byte, added [][]byte) error {
	if d.offsetBoxes {
		return fmt.Errorf("%w: JP2 file declares extensions, indexes or integrity boxes", metadata.ErrUnsupported)
	}
	if len(d.boxes)+len(added) > maxBoxes {
		return fmt.Errorf("%w: too many JP2 boxes after rewrite", metadata.ErrUnsupported)
	}
	parts := [][]byte{[]byte(jp2.JP2Signature)}
	for i, b := range d.boxes {
		if i == d.firstImage {
			parts = append(parts, added...)
		}
		if data, ok := edits[i]; ok {
			parts = append(parts, data)
		} else {
			parts = append(parts, b.raw)
		}
	}
	size := 0
	for _, part := range parts {
		if len(part) > imagelimit.MaxBytes-size {
			return imagelimit.ErrInputTooLarge
		}
		size += len(part)
	}
	for _, part := range parts {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}
