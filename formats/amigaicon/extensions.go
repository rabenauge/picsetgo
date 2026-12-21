package amigaicon

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type iconTail struct {
	toolTypes     [][]byte
	imageEnd, end int
}

// readIconTail follows serialized presence fields. Stored pointers are memory
// addresses, not offsets into the file. No text or raster signature scanning.
func readIconTail(data []byte) (tail iconTail, err error) {
	if len(data) < 78 {
		return tail, errors.New("truncated DiskObject")
	}
	pos := 78
	advance := func(n int) error {
		if n < 0 || n > len(data)-pos {
			return errors.New("truncated serialized DiskObject data")
		}
		pos += n
		return nil
	}
	present := func(off int) bool { return binary.BigEndian.Uint32(data[off:off+4]) != 0 }
	hasDrawer := present(66)
	if hasDrawer {
		if err = advance(56); err != nil {
			return tail, err
		}
	}
	flags := binary.BigEndian.Uint16(data[16:18])
	images := [2]bool{present(22) || flags&4 != 0, present(26) || flags&3 == 2}
	for _, hasImage := range images {
		if !hasImage {
			continue
		}
		if len(data)-pos < 20 {
			return tail, errors.New("truncated serialized icon Image")
		}
		w, h, depth := int(binary.BigEndian.Uint16(data[pos+4:])), int(binary.BigEndian.Uint16(data[pos+6:])), int(binary.BigEndian.Uint16(data[pos+8:]))
		if w < 1 || h < 1 || depth > 8 {
			return tail, errors.New("invalid serialized icon Image dimensions/depth")
		}
		n, err := imagelimit.Bytes((w+15)/16, 2, h, depth)
		if err != nil {
			return tail, err
		}
		if err = advance(20); err != nil {
			return tail, err
		}
		if err = advance(n); err != nil {
			return tail, err
		}
	}
	tail.imageEnd = pos
	readString := func() ([]byte, error) {
		if len(data)-pos < 4 {
			return nil, errors.New("truncated icon string length")
		}
		n := uint64(binary.BigEndian.Uint32(data[pos : pos+4]))
		pos += 4
		if n == 0 || n > uint64(len(data)-pos) {
			return nil, errors.New("invalid or truncated icon string")
		}
		s := data[pos : pos+int(n)]
		pos += int(n)
		if s[len(s)-1] != 0 {
			return nil, errors.New("unterminated icon string")
		}
		return bytes.TrimRight(s, "\x00"), nil
	}
	if present(50) {
		if _, err = readString(); err != nil {
			return tail, err
		}
	}
	if present(54) {
		if len(data)-pos < 4 {
			return tail, errors.New("truncated ToolTypes table")
		}
		size := uint64(binary.BigEndian.Uint32(data[pos : pos+4]))
		pos += 4
		if size < 4 || size%4 != 0 {
			return tail, errors.New("invalid ToolTypes table size")
		}
		count := size/4 - 1
		if count > uint64((len(data)-pos)/5) {
			return tail, errors.New("truncated ToolTypes table")
		}
		if _, err = imagelimit.Bytes(int(count), 24); err != nil {
			return tail, err
		}
		for range int(count) {
			s, e := readString()
			if e != nil {
				return tail, e
			}
			tail.toolTypes = append(tail.toolTypes, s)
		}
	}
	if present(70) {
		if _, err = readString(); err != nil {
			return tail, err
		}
	}
	if hasDrawer && data[47] == 1 {
		if err = advance(6); err != nil {
			return tail, err
		}
	}
	tail.end = pos
	return tail, nil
}

// colorExtensions returns recognized=true even when a color extension failed,
// so classic fallback can be restricted to the actual image section.
func colorExtensions(data []byte, tail iconTail, limits picsetgo.DecodeLimits) (out *picsetgo.Image, recognized bool, warnings []string, limitErr error) {
	if len(data)-tail.end >= 4 && string(data[tail.end:tail.end+4]) == "FORM" {
		recognized = true
		img, err := decodeGlowIconLimited(data[tail.end:], limits)
		if errors.Is(err, picsetgo.ErrDecodeLimit) {
			return nil, true, nil, err
		}
		if err == nil {
			img.Meta["type"] = data[48]
			img.Meta["imageOffset"] = tail.end
			return img, true, nil, nil
		}
		warnings = append(warnings, fmt.Sprintf("GlowIcon ignored: %v", err))
	}
	var lines [2][][]byte
	for _, line := range tail.toolTypes {
		if bytes.HasPrefix(line, []byte("IM1=")) {
			lines[0] = append(lines[0], line[4:])
		}
		if bytes.HasPrefix(line, []byte("IM2=")) {
			lines[1] = append(lines[1], line[4:])
		}
	}
	count := 0
	for _, state := range lines {
		if len(state) > 0 {
			count++
		}
	}
	if count == 0 {
		return nil, recognized, warnings, nil
	}
	recognized = true
	for state, payloads := range lines {
		if len(payloads) == 0 {
			continue
		}
		img, err := decodeNewIconLimited(payloads, limits)
		if errors.Is(err, picsetgo.ErrDecodeLimit) {
			return nil, true, nil, err
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("NewIcon image %d ignored: %v", state+1, err))
			continue
		}
		if out != nil {
			continue
		}
		if state == 1 {
			warnings = append(warnings, "NewIcon normal image unavailable; using selected image")
		}
		colors := (int(payloads[0][3])-0x21)<<6 | (int(payloads[0][4]) - 0x21)
		out = &picsetgo.Image{Image: img, Format: "amigaicon", Meta: map[string]any{
			"variant": "newicon", "width": img.Bounds().Dx(), "height": img.Bounds().Dy(), "type": data[48],
			"colors": colors, "depth": max(1, bits.Len(uint(colors-1))), "imageCount": count, "selectedImage": state == 1,
		}}
	}
	if out != nil {
		out.Warnings = warnings
	}
	return out, recognized, warnings, nil
}
