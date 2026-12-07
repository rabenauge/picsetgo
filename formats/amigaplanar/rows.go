package amigaplanar

import (
	"context"
	"io"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// WalkRows visits one borrowed padded plane row at a time. The row is reused;
// visit must consume it synchronously and must not modify or retain it. All input
// validation and cancellation checks happen before allocation or the first visit.
func WalkRows(ctx context.Context, r Raster, p Profile, layout string, visit func([]byte) error) error {
	if ctx == nil || visit == nil {
		return invalid("row stream needs context and visitor")
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	m, e := Validate(r, p)
	if e != nil {
		return e
	}
	if layout == "" {
		layout = "row-interleaved"
	}
	if layout != "row-interleaved" && layout != "plane-major" {
		return invalid("unknown planar layout")
	}
	row := make([]byte, m.RowBytes)
	planes := m.Planes
	if m.HasMask {
		planes++
	}
	emit := func(y, plane int) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		clear(row)
		for x := 0; x < r.Width; x++ {
			pos := y*r.Width + x
			set := r.Indices[pos]&(1<<plane) != 0
			if plane == m.Planes {
				set = r.Mask[pos] != 0
			}
			if set {
				row[x/8] |= 0x80 >> uint(x%8)
			}
		}
		return visit(row)
	}
	if layout == "plane-major" {
		for plane := 0; plane < planes; plane++ {
			for y := 0; y < r.Height; y++ {
				if e := emit(y, plane); e != nil {
					return e
				}
			}
		}
	} else {
		for y := 0; y < r.Height; y++ {
			for plane := 0; plane < planes; plane++ {
				if e := emit(y, plane); e != nil {
					return e
				}
			}
		}
	}
	return ctx.Err()
}

// WritePlanar streams exact uncompressed plane bytes, without owning writer or
// raster. A partial write is a failure even when the writer supplies no error.
func WritePlanar(ctx context.Context, w io.Writer, r Raster, p Profile, layout string) error {
	if nativeexport.NilWriter(w) {
		return invalid("row stream needs writer")
	}
	return WalkRows(ctx, r, p, layout, func(row []byte) error {
		n, e := w.Write(row)
		if e != nil {
			return e
		}
		if n != len(row) {
			return io.ErrShortWrite
		}
		return nil
	})
}
