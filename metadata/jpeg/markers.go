package jpeg

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
)

const (
	xmpHeader      = "http://ns.adobe.com/xap/1.0/\x00"
	extendedHeader = "http://ns.adobe.com/xmp/extension/\x00"
	maxNativeBytes = 16 << 20
	maxSegments    = 16384
)

type segment struct {
	start, end int // includes the marker, excludes preceding FF fill bytes
	id         byte
	kind       string
	payload    []byte
	fields     metadata.Fields
	opaque     bool
}

type document struct {
	tech          metadata.TechnicalMetadata
	width, height int
	insert        int
	markerCount   int
	end           int
	segments      []segment
	warnings      []string
	extended, mpf bool
}

func kindOf(id byte, b []byte) string {
	switch {
	case id == 0xfe:
		return "COM"
	case id == 0xe1 && bytes.HasPrefix(b, []byte(exifID)):
		return "EXIF"
	case id == 0xe1 && bytes.HasPrefix(b, []byte(xmpHeader)):
		return "XMP"
	case id == 0xe1 && bytes.HasPrefix(b, []byte(extendedHeader)):
		return "ExtendedXMP"
	case id == 0xed && bytes.HasPrefix(b, []byte(photoshopID)):
		return "IPTC"
	case id == 0xe2 && bytes.HasPrefix(b, []byte("MPF\x00")):
		return "MPF"
	default:
		return fmt.Sprintf("APP%d", id-0xe0)
	}
}

// nextMarker leaves entropy bytes, FF00 byte stuffing, restart markers and
// fill bytes in the original stream, including between progressive scans.
func nextMarker(ctx context.Context, data []byte, pos int, scan bool) (int, int, error) {
	for pos < len(data) {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		if scan {
			block := data[pos : pos+min(len(data)-pos, 64<<10)]
			i := bytes.IndexByte(block, 0xff)
			if i < 0 {
				pos += len(block)
				continue
			}
			pos += i
		}
		if data[pos] != 0xff {
			return 0, 0, errors.New("JPEG: expected marker")
		}
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos == len(data) {
			break
		}
		id := data[pos]
		if scan && (id == 0 || id >= 0xd0 && id <= 0xd7) {
			pos++
			continue
		}
		return pos - 1, pos + 1, nil
	}
	return 0, 0, errors.New("JPEG: missing end marker")
}

func isFrame(id byte) bool { return id >= 0xc0 && id <= 0xcf && id != 0xc4 && id != 0xc8 && id != 0xcc }

func parseJPEG(ctx context.Context, data []byte) (*document, error) {
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return nil, errors.New("JPEG: missing start marker")
	}
	doc := &document{insert: 2}
	var scan, hasScan bool
	nativeBytes := 0
	for pos, count := 2, 0; count < maxSegments; count++ {
		leading := pos == doc.insert
		start, next, err := nextMarker(ctx, data, pos, scan)
		if err != nil {
			return nil, err
		}
		id := data[next-1]
		scan = false
		switch {
		case id == 0xd9:
			if !hasScan || doc.width == 0 || doc.height == 0 {
				return nil, errors.New("JPEG: missing frame or scan")
			}
			doc.markerCount = count + 1
			doc.end = next
			return doc, nil
		case id == 1:
			pos = next
			continue
		case id < 0xc0 || id >= 0xd0 && id <= 0xd8:
			return nil, fmt.Errorf("JPEG: unexpected marker FF%02X", id)
		}
		if len(data)-next < 2 {
			return nil, errors.New("JPEG: truncated segment")
		}
		size := int(binary.BigEndian.Uint16(data[next:]))
		if size < 2 || size > len(data)-next {
			return nil, errors.New("JPEG: invalid segment length")
		}
		pos = next + size
		b := data[next+2 : pos]
		switch {
		case isFrame(id):
			if len(b) < 6 || b[5] == 0 || len(b) != 6+3*int(b[5]) {
				return nil, errors.New("JPEG: invalid frame header")
			}
			if doc.width != 0 {
				return nil, fmt.Errorf("%w: hierarchical JPEG", metadata.ErrUnsupported)
			}
			doc.tech = metadata.TechnicalMetadata{FileSize: int64(len(data)), Compression: "JPEG", ByteOrder: "big", HasAlpha: new(false), Lossless: new(id&3 == 3)}
			doc.tech.SetChannels(int(b[5]), int(b[0]))
			switch b[5] {
			case 1:
				doc.tech.ColorModel = "Gray"
			case 3:
				if b[6] == 'R' && b[9] == 'G' && b[12] == 'B' {
					doc.tech.ColorModel = "RGB"
				} else if b[6] == 1 && b[9] == 2 && b[12] == 3 {
					doc.tech.ColorModel = "YCbCr"
				}
			case 4:
				if b[6] == 'C' && b[9] == 'M' && b[12] == 'Y' && b[15] == 'K' {
					doc.tech.ColorModel = "CMYK"
				}
			}
			doc.height = int(binary.BigEndian.Uint16(b[1:]))
			doc.width = int(binary.BigEndian.Uint16(b[3:]))
			if doc.width == 0 {
				return nil, errors.New("JPEG: invalid width")
			}
		case id == 0xda:
			if doc.width == 0 || len(b) < 4 || b[0] == 0 || len(b) != 4+2*int(b[0]) {
				return nil, errors.New("JPEG: invalid scan header")
			}
			scan, hasScan = true, true
		case id == 0xdc:
			if !hasScan || len(b) != 2 || doc.height != 0 {
				return nil, errors.New("JPEG: invalid DNL")
			}
			doc.height = int(binary.BigEndian.Uint16(b))
			if doc.height == 0 {
				return nil, errors.New("JPEG: invalid DNL height")
			}
		case id >= 0xe0 && id <= 0xef || id == 0xfe:
			nativeBytes += len(b)
			if nativeBytes > maxNativeBytes {
				return nil, errors.New("JPEG: metadata exceeds 16 MiB")
			}
			s := segment{start: start, end: pos, id: id, payload: b, kind: kindOf(id, b)}
			if leading && (id == 0xe0 || s.kind == "EXIF") {
				doc.insert = pos
			}
			switch s.kind {
			case "EXIF":
				s.fields, err = parseEXIF(b)
			case "IPTC":
				s.fields, err = parseIPTC(b)
			case "XMP":
				s.fields, err = parseXMP(b[len(xmpHeader):])
			case "ExtendedXMP":
				doc.extended = true
			case "MPF":
				doc.mpf = true
			}
			if err != nil {
				if !errors.Is(err, metadata.ErrUnsupported) {
					return nil, err
				}
				s.opaque = true
				doc.warnings = append(doc.warnings, err.Error())
			}
			doc.segments = append(doc.segments, s)
		}
	}
	return nil, errors.New("JPEG: too many marker segments")
}
