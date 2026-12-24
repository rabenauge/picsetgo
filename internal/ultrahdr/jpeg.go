// Package ultrahdr locates auxiliary JPEGs and reads their gain parameters
// without decoding either raster.
package ultrahdr

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image/jpeg"
	"math"

	"github.com/rabenauge/picsetgo/internal/exiforient"
	"github.com/rabenauge/picsetgo/internal/jpegstream"
	"github.com/rabenauge/picsetgo/metadata"
)

var errGainMap = errors.New("Ultra HDR JPEG: missing or invalid gain map")

type location struct{ offset, size int }

// Find returns nil, nil for ordinary JPEGs. Invalid gain data is a nonfatal
// diagnostic for callers that can still use the primary JPEG.
func Find(ctx context.Context, data []byte) (*metadata.GainMapMetadata, error) {
	var primary *packet
	var iso, mpf bool
	for id, b := range exiforient.JPEGSegments(data) {
		switch {
		case id == 0xe1 && bytes.HasPrefix(b, []byte(xmpHeader)) && bytes.Contains(b, []byte(GainNS)):
			if p := parseXMP(b[len(xmpHeader):]); p != nil {
				primary = p
			}
		case id == 0xe2 && bytes.HasPrefix(b, []byte(ISOHeader+"\x00\x00")) && len(b) >= len(ISOHeader)+4:
			iso = true
		case id == 0xe2 && bytes.HasPrefix(b, []byte("MPF\x00")):
			mpf = true
		}
	}
	if primary == nil && !iso && !mpf {
		return nil, nil
	}
	end, locations := extent(ctx, data)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if end == 0 {
		return nil, errGainMap
	}
	if primary != nil && primary.size != 0 {
		if primary.skip > len(data)-end {
			return nil, errGainMap
		}
		locations = []location{{end + primary.skip, primary.size}}
	} else if len(locations) == 0 && (primary != nil || iso) {
		locations = []location{{end, len(data) - end}}
	}
	for _, loc := range locations {
		if loc.offset < end || loc.offset > len(data) || loc.size > len(data)-loc.offset {
			continue
		}
		b := data[loc.offset : loc.offset+loc.size]
		if m := secondary(b); m != nil {
			n, _ := extent(ctx, b)
			if n == 0 {
				continue
			}
			m.Offset, m.Size = loc.offset, n
			return m, nil
		}
	}
	if primary != nil || iso {
		return nil, errGainMap
	}
	return nil, ctx.Err()
}

func secondary(data []byte) *metadata.GainMapMetadata {
	var xmp, iso *metadata.GainMapMetadata
	var channels int
	for id, b := range exiforient.JPEGSegments(data) {
		switch {
		case id == 0xe1 && bytes.HasPrefix(b, []byte(xmpHeader)) && bytes.Contains(b, []byte(GainNS)):
			if p := parseXMP(b[len(xmpHeader):]); p != nil {
				xmp = p.parameters()
			}
		case id == 0xe2 && bytes.HasPrefix(b, []byte(ISOHeader)):
			iso = parseISO(b[len(ISOHeader):])
		case id >= 0xc0 && id <= 0xc2 && len(b) >= 6:
			channels = int(b[5])
		}
	}
	m := iso
	if !valid(m) {
		m = xmp
	}
	if !valid(m) || (channels != 1 && channels != 3) {
		return nil
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	m.Width, m.Height, m.Channels = cfg.Width, cfg.Height, channels
	return m
}

func valid(m *metadata.GainMapMetadata) bool {
	if m == nil || m.HDRCapacityMin < 0 || m.HDRCapacityMax <= m.HDRCapacityMin {
		return false
	}
	for i, g := range m.Gamma {
		// Even the brightest permitted pixel must fit the float32 API.
		maxGain := math.Exp2(max(m.GainMapMin[i], m.GainMapMax[i]))
		if g <= 0 || (1+math.Abs(m.OffsetSDR[i]))*maxGain+math.Abs(m.OffsetHDR[i]) > math.MaxFloat32 {
			return false
		}
		if m.Standard == "XMP" && (m.OffsetSDR[i] < 0 || m.OffsetHDR[i] < 0) {
			return false
		}
	}
	return true
}

// extent walks through entropy-coded scans instead of searching for an EOI
// byte pair that could belong to an EXIF thumbnail or other APP payload.
func extent(ctx context.Context, data []byte) (int, []location) {
	if !bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		return 0, nil
	}
	var locations []location
	var scan, seenScan bool
	for pos := 2; pos < len(data); {
		_, next, err := jpegstream.NextMarker(ctx, data, pos, scan)
		if err != nil {
			break
		}
		id := data[next-1]
		if id == 0xd9 && seenScan {
			return next, locations
		}
		if id == 1 {
			pos = next
			continue
		}
		if id == 0xd8 || id == 0xd9 || len(data)-next < 2 {
			break
		}
		n := int(binary.BigEndian.Uint16(data[next:]))
		if n < 2 || n > len(data)-next {
			break
		}
		pos = next + n
		if id == 0xe2 && locations == nil && bytes.HasPrefix(data[next+2:pos], []byte("MPF\x00")) {
			locations = mpEntries(data[next+6:pos], next+6)
		}
		scan = id == 0xda
		seenScan = seenScan || scan
	}
	return 0, nil
}

// MP Entry offsets are relative to the TIFF byte-order field in APP2.
func mpEntries(b []byte, base int) []location {
	if len(b) < 8 {
		return nil
	}
	var order binary.ByteOrder
	switch string(b[:4]) {
	case "MM\x00*":
		order = binary.BigEndian
	case "II*\x00":
		order = binary.LittleEndian
	default:
		return nil
	}
	off := order.Uint32(b[4:])
	if off > uint32(len(b)-2) {
		return nil
	}
	rows := b[off+2:]
	for range order.Uint16(b[off:]) {
		if len(rows) < 12 {
			return nil
		}
		row := rows[:12]
		rows = rows[12:]
		if order.Uint16(row) != 0xb002 || order.Uint16(row[2:]) != 7 {
			continue
		}
		count, start := order.Uint32(row[4:]), order.Uint32(row[8:])
		if count < 32 || count%16 != 0 || uint64(start)+uint64(count) > uint64(len(b)) {
			return nil
		}
		var result []location
		last := uint64(0)
		for i := start + 16; i < start+count; i += 16 {
			n := uint64(order.Uint32(b[i+4:]))
			pos := uint64(base) + uint64(order.Uint32(b[i+8:]))
			if pos < last || n == 0 || pos+n > math.MaxInt {
				continue
			}
			result = append(result, location{int(pos), int(n)})
			last = pos + n
		}
		return result
	}
	return nil
}
