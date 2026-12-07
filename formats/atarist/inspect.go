package atarist

import (
	"context"
	"encoding/binary"
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func Inspect(data []byte, o Options) (Header, error) {
	return InspectContext(context.Background(), data, o)
}

// InspectContext validates complete packets/geometry before pixel/component
// allocation. Raw screen bytes never identify a machine without explicit hints.
func InspectContext(ctx context.Context, data []byte, o Options) (Header, error) {
	if ctx == nil {
		return Header{}, errors.New("atarist: context missing")
	}
	if e := ctx.Err(); e != nil {
		return Header{}, e
	}
	if len(data) > 64<<20 || len(o.Palette) > 256 || len(o.Filename) > 4096 || !utf8.ValidString(o.Filename) {
		return Header{}, errors.New("atarist: input/options exceed supported bounds")
	}
	if o.FormatID == "" {
		ext := strings.ToLower(filepath.Ext(o.Filename))
		if ext == ".neo" && len(data) == 32128 {
			o.FormatID = "atari-st.neochrome"
			return InspectContext(ctx, data, o)
		}
		if len(data) >= 34 {
			res := int(binary.BigEndian.Uint16(data))
			if _, ok := modeAt(res & 0x7fff); ok {
				candidate := o
				candidate.FormatID = "atari-st.degas"
				if res&0x8000 != 0 {
					candidate.FormatID = "atari-st.degas-compressed"
				}
				if h, e := InspectContext(ctx, data, candidate); e == nil {
					return h, nil
				} else if ctx.Err() != nil {
					return Header{}, ctx.Err()
				}
			}
		}
		if len(data) == 32128 {
			o.FormatID = "atari-st.neochrome"
			return InspectContext(ctx, data, o)
		}
		return Header{}, errors.New("atarist: no recognized screen; RAW needs an explicit format and mode")
	}
	var h Header
	switch o.FormatID {
	case "atari-st.raw-planar":
		var ok bool
		h, ok = modeHeader(o.ModeID)
		if !ok {
			return Header{}, errors.New("atarist: RAW requires a known mode")
		}
		if o.ModeID != "st-high" && o.Palette == nil {
			return Header{}, errors.New("atarist: RAW color mode requires a palette")
		}
		if len(data) < 32000 {
			return Header{}, errors.New("atarist: RAW screen requires 32000 bytes")
		}
		h.storedEnd = len(data)
	case "atari-st.neochrome":
		if len(data) != 32128 {
			return Header{}, errors.New("atarist: NEOchrome requires 32128 bytes")
		}
		if binary.BigEndian.Uint16(data[2:4])&3 != 0 {
			return Header{}, errors.New("atarist: NEOchrome supports ST Low only")
		}
		h, _ = modeHeader("st-low")
		h.screenOffset, h.storedEnd, h.resolution = 128, 32128, int(binary.BigEndian.Uint16(data[2:4]))
	case "atari-st.degas", "atari-st.degas-compressed":
		if len(data) < 34 {
			return Header{}, errors.New("atarist: incomplete DEGAS header")
		}
		res := int(binary.BigEndian.Uint16(data))
		var ok bool
		h, ok = modeAt(res & 0x7fff)
		if !ok {
			return Header{}, errors.New("atarist: unsupported DEGAS resolution")
		}
		h.resolution, h.compressed, h.screenOffset = res, res&0x8000 != 0, 34
		if h.compressed != (o.FormatID == "atari-st.degas-compressed") {
			return Header{}, errors.New("atarist: explicitly selected PI/PC family disagrees with header")
		}
		if !h.compressed {
			if len(data) != 32034 && len(data) != 32066 {
				return Header{}, errors.New("atarist: uncompressed screen permits only an optional 32-byte footer")
			}
			h.storedEnd = 32034
			if len(data) == 32066 {
				h.footerOffset, h.footerBytes = 32034, 32
			}
		} else {
			consumed, e := unpack(ctx, data[34:], nil)
			if e != nil {
				return Header{}, e
			}
			h.storedEnd = 34 + consumed
			tail := data[h.storedEnd:]
			if len(tail) == 32 || len(tail) > 32 && eliteFooter(tail[:32]) {
				h.footerOffset, h.footerBytes = h.storedEnd, 32
			}
			if len(tail) > h.footerBytes {
				h.trailingOffset = h.storedEnd + h.footerBytes
			}
		}
	default:
		return Header{}, errors.New("atarist: unknown format")
	}
	h.FormatID = o.FormatID
	// Indexed pixels+straight RGBA and all owned native component/trailer arrays.
	h.PayloadBytes = int64(h.Width*h.Height)*5 + int64(len(data))*2 + (128 << 10)
	if e := ctx.Err(); e != nil {
		return Header{}, e
	}
	return h, nil
}
func eliteFooter(data []byte) bool {
	if len(data) != 32 {
		return false
	}
	for i := 0; i < 16; i++ {
		limit := uint16(15)
		if i >= 8 {
			limit = 2
		}
		if i >= 12 {
			limit = 128
		}
		if binary.BigEndian.Uint16(data[i*2:]) > limit {
			return false
		}
	}
	return true
}
