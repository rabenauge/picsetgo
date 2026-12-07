package iff

import (
	"context"
	"encoding/binary"
	"io"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// EncodeIndexedContext streams a complete static indexed ILBM. Explicit semantic
// indices and ordered/unused registers remain intact. Inputs and writer are only
// borrowed for this synchronous call; the caller owns their lifetime and budget.
func EncodeIndexedContext(ctx context.Context, w io.Writer, r planar.Raster, p planar.Profile, compression string) error {
	if ctx == nil || nativeexport.NilWriter(w) {
		return planar.ErrInvalid
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	m, e := planar.Validate(r, p)
	if e != nil {
		return e
	}
	if compression == "" {
		compression = "none"
	}
	if compression != "none" && compression != "byterun1" {
		return nativeexport.InvalidOptions("ILBM compression must be none or byterun1")
	}
	compressed := compression == "byterun1"
	var packed []byte
	bodyBytes := m.EncodedBytes
	if compressed {
		packed = make([]byte, 0, m.RowBytes*2)
		bodyBytes = 0
		if e = planar.WalkRows(ctx, r, p, "row-interleaved", func(row []byte) error {
			packed = appendByteRunRow(packed[:0], row)
			bodyBytes += int64(len(packed))
			return nil
		}); e != nil {
			return e
		}
	}
	palette := r.Palette
	if m.ModeID == "ocs-ehb" {
		palette = palette[:min(32, len(palette))]
	}
	total := int64(12+28+8+len(palette)*3+(len(palette)*3)%2+12+8) + bodyBytes + bodyBytes%2
	for _, section := range r.Preserved {
		n := int64(len(section.Data))
		total += 8 + n + n%2
	}
	if total > planar.MaxBytes {
		return nativeexport.InvalidOptions("ILBM output exceeds64MiB")
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	bmhd := make([]byte, 20)
	binary.BigEndian.PutUint16(bmhd[0:2], uint16(r.Width))
	binary.BigEndian.PutUint16(bmhd[2:4], uint16(r.Height))
	bmhd[8], bmhd[14], bmhd[15] = byte(m.Planes), byte(m.AspectX), byte(m.AspectY)
	if m.HasMask {
		bmhd[9] = 1
	}
	if compressed {
		bmhd[10] = 1
	}
	binary.BigEndian.PutUint16(bmhd[12:14], r.TransparentColor)
	binary.BigEndian.PutUint16(bmhd[16:18], uint16(m.PageWidth))
	binary.BigEndian.PutUint16(bmhd[18:20], uint16(m.PageHeight))
	cmap := make([]byte, len(palette)*3)
	for i, c := range palette {
		cmap[3*i], cmap[3*i+1], cmap[3*i+2] = c.R, c.G, c.B
	}
	// The selected profile overrides the input monitor and mode bits. Full
	// display database IDs make PAL/NTSC independent of the host's monitor.
	camg := r.CAMG &^ uint32(0xffff1000|0x8000|0x20|0x4|0x800|0x80)
	if m.VideoStandard == "ntsc" {
		camg |= 0x00011000
	} else {
		camg |= 0x00021000
	}
	if m.PageWidth == 640 {
		camg |= 0x8000
	}
	if m.PageWidth == 1280 {
		camg |= 0x8020 // SUPER_KEY includes HIRES.
	}
	if m.Interlaced {
		camg |= 4
	}
	if m.ModeID == "ocs-ehb" {
		camg |= 0x80
	}
	camgData := make([]byte, 4)
	binary.BigEndian.PutUint32(camgData, camg)
	header := []byte("FORM\x00\x00\x00\x00ILBM")
	binary.BigEndian.PutUint32(header[4:8], uint32(total-8))
	if e = nativeexport.Write(w, header); e != nil {
		return e
	}
	for _, section := range []planar.Chunk{{ID: "BMHD", Data: bmhd}, {ID: "CMAP", Data: cmap}, {ID: "CAMG", Data: camgData}} {
		if e = writeExportChunk(w, section.ID, section.Data); e != nil {
			return e
		}
	}
	for _, section := range r.Preserved {
		if e = ctx.Err(); e != nil {
			return e
		}
		if e = writeExportChunk(w, section.ID, section.Data); e != nil {
			return e
		}
	}
	bodyHeader := []byte("BODY\x00\x00\x00\x00")
	binary.BigEndian.PutUint32(bodyHeader[4:8], uint32(bodyBytes))
	if e = nativeexport.Write(w, bodyHeader); e != nil {
		return e
	}
	if e = planar.WalkRows(ctx, r, p, "row-interleaved", func(row []byte) error {
		if compressed {
			packed = appendByteRunRow(packed[:0], row)
			row = packed
		}
		return nativeexport.Write(w, row)
	}); e != nil {
		return e
	}
	if bodyBytes%2 != 0 {
		return nativeexport.Write(w, []byte{0})
	}
	return ctx.Err()
}
