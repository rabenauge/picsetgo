package vtf

import (
	"bufio"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/klauspost/compress/zstd"
)

func (h header) decodeBase(r io.ReaderAt) (image.Image, error) {
	if h.aux.start != 0 {
		aux := bufio.NewReader(io.NewSectionReader(r, h.aux.start, h.aux.end-h.aux.start))
		var info [8]byte
		if _, err := io.ReadFull(aux, info[:]); err != nil {
			return nil, fmt.Errorf("VTF AXC header: %w", err)
		}
		length := int64(binary.LittleEndian.Uint32(info[:]))
		if length < 4 || length > h.aux.end-h.aux.start-4 {
			return nil, errors.New("invalid VTF AXC length")
		}
		level := int16(binary.LittleEndian.Uint16(info[4:]))
		if level != 0 {
			method := int16(binary.LittleEndian.Uint16(info[6:]))
			// Earlier Strata writers stored a single signed 32-bit zlib level.
			if method <= 0 {
				method = 8
			}
			chunk, err := h.compressedBase(aux, length)
			if err != nil {
				return nil, err
			}
			return h.inflateBase(io.NewSectionReader(r, chunk.start, chunk.end-chunk.start), method)
		}
	}
	base, err := h.rawBase(true)
	if err != nil {
		return nil, err
	}
	return h.readPixels(io.NewSectionReader(r, base, h.format.surfaceSize(h.width, h.height)))
}

// AXC stores one length per mip/frame/face, in image storage order. All
// volume slices belonging to that mip/frame/face share a compressed stream.
func (h header) compressedBase(aux io.Reader, length int64) (resourceSpan, error) {
	var base resourceSpan
	perMip := h.frames * h.faces
	entries := h.mips * perMip
	if length != 4+4*int64(entries) {
		return base, errors.New("invalid VTF AXC chunk count")
	}
	baseIndex := entries - perMip
	offset := h.image.start
	for i := range entries {
		var raw [4]byte
		if _, err := io.ReadFull(aux, raw[:]); err != nil {
			return base, fmt.Errorf("VTF AXC length table: %w", err)
		}
		n := int64(binary.LittleEndian.Uint32(raw[:]))
		if n == 0 || n > h.image.end-offset {
			return base, errors.New("compressed VTF image exceeds resource bounds")
		}
		if i == baseIndex {
			base = resourceSpan{offset, offset + n}
		}
		offset += n
	}
	return base, nil
}

func (h header) inflateBase(encoded *io.SectionReader, method int16) (image.Image, error) {
	slice := h.format.surfaceSize(h.width, h.height)
	if slice > imagelimit.MaxBytes/int64(h.depth) {
		return nil, errors.New("inflated VTF surface exceeds size limit")
	}
	var raw io.Reader
	var buffered *bufio.Reader
	switch method {
	case 8:
		buffered = bufio.NewReader(encoded)
		decoder, err := zlib.NewReader(buffered)
		if err != nil {
			return nil, err
		}
		defer decoder.Close()
		raw = decoder
	case 93:
		decoder, err := zstd.NewReader(encoded, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(imagelimit.MaxBytes))
		if err != nil {
			return nil, err
		}
		defer decoder.Close()
		raw = decoder
	default:
		return nil, fmt.Errorf("unsupported VTF AXC compression method %d", method)
	}
	img, err := h.readPixels(raw)
	if err != nil {
		return nil, err
	}
	if _, err := io.CopyN(io.Discard, raw, slice*int64(h.depth-1)); err != nil {
		return nil, err
	}
	// Read through EOF for the checksum, and reject extra output or input.
	var extra [1]byte
	if n, err := io.ReadFull(raw, extra[:]); n != 0 {
		return nil, errors.New("inflated VTF surface exceeds expected size")
	} else if err != io.EOF {
		return nil, err
	}
	position, _ := encoded.Seek(0, io.SeekCurrent)
	if position != encoded.Size() || (buffered != nil && buffered.Buffered() != 0) {
		return nil, errors.New("unused compressed VTF surface data")
	}
	return img, nil
}
