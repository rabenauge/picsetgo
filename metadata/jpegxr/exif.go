package jpegxr

import (
	"context"
	"fmt"
	"slices"

	"github.com/rabenauge/picsetgo/internal/jpegxrfile"
	"github.com/rabenauge/picsetgo/metadata"
)

func (out *inspection) readChildDirectory(ctx context.Context, d *document, e entry) error {
	if e.kind() != 4 || e.count() != 1 {
		return fmt.Errorf("JPEG XR: invalid EXIF/GPS directory pointer")
	}
	if out.exifSeen == nil {
		out.exifSeen = make(map[uint32]bool)
	}
	name := "ExifIFD"
	if e.tag() == tagGPS {
		name = "GPSIFD"
	}
	return out.readEXIFDirectory(ctx, d, name, e.word(), 0)
}

// Annex A keeps TIFF offsets relative to the containing file. Expose the
// directory and its out-of-line values with their original offsets.
func (out *inspection) readEXIFDirectory(ctx context.Context, d *document, name string, off uint32, depth int) error {
	if off == 0 || out.exifSeen[off] {
		return nil
	}
	if depth >= 16 || len(out.exifSeen) >= 256 {
		return fmt.Errorf("%w: JPEG XR EXIF directory limit", metadata.ErrUnsupported)
	}
	out.exifSeen[off] = true
	count, err := d.external(uint64(off), 2)
	if err != nil {
		return fmt.Errorf("JPEG XR %s: %w", name, err)
	}
	size := 2 + uint64(le.Uint16(count))*jpegxrfile.EntrySize
	dir, err := d.external(uint64(off), size)
	if err != nil {
		return fmt.Errorf("JPEG XR %s: %w", name, err)
	}
	if err := out.addNative("EXIF", name, fmt.Sprintf("file offset %d", off), dir); err != nil {
		return err
	}
	for raw := range slices.Chunk(dir[2:], jpegxrfile.EntrySize) {
		if err := ctx.Err(); err != nil {
			return err
		}
		e := entry(raw)
		width := typeWidth(e.kind())
		if e.kind() == 13 {
			width = 4 // TIFF IFD offset.
		}
		length := uint64(e.count()) * width
		var payload []byte
		if length > 4 {
			payload, err = d.external(uint64(e.word()), length)
			if err != nil {
				return fmt.Errorf("JPEG XR %s tag %#04x: %w", name, e.tag(), err)
			}
			if err := out.addNative("EXIF", fmt.Sprintf("%s tag %#04x", name, e.tag()),
				fmt.Sprintf("file offset %d", e.word()), payload); err != nil {
				return err
			}
		} else {
			payload = e[8 : 8+length]
		}
		if e.kind() != 4 && e.kind() != 13 {
			continue
		}
		var child string
		switch e.tag() {
		case 0x014a:
			child = "SubIFD"
		case tagEXIF:
			child = "ExifIFD"
		case tagGPS:
			child = "GPSIFD"
		case 0xa005:
			child = "InteropIFD"
		default:
			continue
		}
		if len(payload)/4 > 256 {
			return fmt.Errorf("%w: too many JPEG XR EXIF directory pointers", metadata.ErrUnsupported)
		}
		for childOff := range slices.Chunk(payload, 4) {
			if err := out.readEXIFDirectory(ctx, d, child, le.Uint32(childOff), depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}
