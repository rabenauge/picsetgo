package vtf

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"slices"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type header struct {
	width, height, depth int
	mips, frames, faces  int
	minor, flags         uint32
	format               formatID
	image, aux           resourceSpan
}

func readHeader(r io.Reader) (header, error) {
	var h header
	var raw [80]byte
	if r == nil {
		return h, errors.New("nil VTF reader")
	}
	if _, err := io.ReadFull(r, raw[:63]); err != nil {
		return h, fmt.Errorf("VTF header: %w", err)
	}
	if string(raw[:4]) != Magic {
		return h, errors.New("missing VTF signature")
	}
	le := binary.LittleEndian
	major, minor := le.Uint32(raw[4:]), le.Uint32(raw[8:])
	if major != 7 || minor > 6 {
		return h, fmt.Errorf("unsupported VTF version %d.%d", major, minor)
	}
	size := int64(le.Uint32(raw[12:]))
	fixed := 63
	if minor >= 3 {
		fixed = 80
	} else if minor == 2 {
		fixed = 65
	}
	if size < int64(fixed) || size > imagelimit.MaxBytes {
		return h, errors.New("invalid VTF header size")
	}
	if _, err := io.ReadFull(r, raw[63:fixed]); err != nil {
		return h, fmt.Errorf("VTF header: %w", err)
	}
	h.minor, h.flags = minor, le.Uint32(raw[20:])
	h.width, h.height = int(le.Uint16(raw[16:])), int(le.Uint16(raw[18:]))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	h.depth, h.faces = 1, 1
	if minor >= 2 {
		// Some 2D VTFs explicitly store zero in the depth field.
		h.depth = max(1, int(le.Uint16(raw[63:])))
	}
	if h.flags&0x4000 != 0 {
		if h.depth != 1 {
			return h, errors.New("invalid VTF volume cubemap")
		}
		h.faces = 6
		if minor < 5 && le.Uint16(raw[26:]) != 0xffff {
			h.faces++
		}
	}
	h.frames, h.mips = int(le.Uint16(raw[24:])), int(raw[56])
	if h.frames == 0 || h.mips == 0 || h.mips > bits.Len(uint(max(h.width, h.height, h.depth))) {
		return h, errors.New("invalid VTF frame or mipmap count")
	}
	h.format = formatID(le.Uint32(raw[52:]))
	if !h.format.supported() {
		return h, fmt.Errorf("unsupported VTF pixel format %d", h.format)
	}
	if h.format.hdr() {
		if _, err := imagelimit.Bytes(h.width, h.height, 6); err != nil {
			return h, err
		}
	}
	if h.format == dxt1 && h.flags&0x1000 != 0 {
		h.format = dxt1Alpha
	}

	h.image = resourceSpan{size, imagelimit.MaxBytes}
	count := le.Uint32(raw[68:])
	if count == 0 {
		w, height := int(raw[61]), int(raw[62])
		if (w == 0) != (height == 0) {
			return h, errors.New("invalid VTF thumbnail dimensions")
		}
		if w != 0 {
			f := formatID(le.Uint32(raw[57:]))
			if !f.supported() {
				return h, errors.New("unsupported VTF thumbnail format")
			}
			h.image.start += f.surfaceSize(w, height)
		}
	} else {
		var err error
		h.image, h.aux, err = readResources(r, count, size, minor)
		if err != nil {
			return h, err
		}
	}

	return h, nil
}

type resourceSpan struct{ start, end int64 }

func readResources(r io.Reader, count uint32, headerSize int64, minor uint32) (img, aux resourceSpan, err error) {
	if count > 32 || 80+8*int64(count) > headerSize {
		return img, aux, errors.New("invalid VTF resource directory size")
	}
	var offsets []int64
	var entry [8]byte
	for range count {
		if _, err := io.ReadFull(r, entry[:]); err != nil {
			return img, aux, fmt.Errorf("VTF resource directory: %w", err)
		}
		tag := binary.LittleEndian.Uint32(entry[:]) & 0xffffff
		var resource *resourceSpan
		switch {
		case tag == 0x30:
			resource = &img
		case minor == 6 && tag == 0x435841:
			resource = &aux // "AXC"
		}
		offset := int64(binary.LittleEndian.Uint32(entry[4:]))
		if resource != nil {
			if entry[3] != 0 || resource.start != 0 {
				return img, aux, errors.New("invalid or duplicate VTF image or compression resource")
			}
			resource.start = offset
		}
		if entry[3]&2 == 0 {
			if offset < headerSize || offset > imagelimit.MaxBytes {
				return img, aux, errors.New("invalid external VTF resource offset")
			}
			offsets = append(offsets, offset)
		}
	}
	if img.start == 0 {
		return img, aux, errors.New("missing VTF image resource")
	}
	// The next external resource bounds each payload, even if the directory
	// lists entries in a different order than their data.
	slices.Sort(offsets)
	for _, resource := range []*resourceSpan{&img, &aux} {
		if resource.start == 0 {
			continue
		}
		i, _ := slices.BinarySearch(offsets, resource.start)
		resource.end = imagelimit.MaxBytes
		if i+1 < len(offsets) {
			resource.end = offsets[i+1]
		}
	}
	return img, aux, nil
}

// Disk order runs from the smallest mip to the base. Each mip contains
// all frames, faces and depth slices, in that order.
func (h header) rawBase(requireExactSize bool) (int64, error) {
	offset := h.image.start
	var base int64
	for level := h.mips - 1; level >= 0; level-- {
		w, height, depth := max(1, h.width>>level), max(1, h.height>>level), max(1, h.depth>>level)
		surface := h.format.surfaceSize(w, height)
		surfaces := int64(depth) * int64(h.faces) * int64(h.frames)
		if surface > (h.image.end-offset)/surfaces {
			return 0, errors.New("VTF image data exceeds resource bounds")
		}
		if level == 0 {
			base = offset
		}
		offset += surface * surfaces
	}
	// These IDs also denote packed or depth formats in another engine branch.
	switch h.format {
	case ati1nASW, ati2nASW, ati1nSDK2013, ati2nSDK2013:
		if requireExactSize && offset != h.image.end {
			return 0, fmt.Errorf("VTF format %d image resource size does not match %s", h.format, formats[h.format].name)
		}
	}
	return base, nil
}
