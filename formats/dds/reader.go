package dds

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// Decode reads the largest DDS mipmap and returns a *picsetgo.Image through
// the standard image.Image interface. The caller owns the reader.
func Decode(r io.Reader) (image.Image, error) {
	img, err := DecodeMipLevel(r, 0)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeReader decodes the largest mipmap using the registry's streaming path.
func (Decoder) DecodeReader(r io.Reader) (*picsetgo.Image, error) {
	return decodeMipReader(r, 0)
}

// DecodeMipLevel reads a DDS file and decodes the given zero-based mipmap.
// Seekable inputs skip other levels. Forward-only inputs scan them to determine
// the complete mipmap count. The caller owns the reader.
func DecodeMipLevel(r io.Reader, level int) (*picsetgo.Image, error) {
	img, err := decodeMipReader(r, level)
	if err != nil && !errors.Is(err, imagelimit.ErrInputTooLarge) {
		return nil, &picsetgo.DecodeError{Format: "dds", Err: err}
	}
	return img, err
}

func readTextureHeader(r io.Reader) (textureHeader, error) {
	if r == nil {
		return textureHeader{}, errors.New("picsetgo: nil reader")
	}
	var data [dx10PixelOffset]byte
	n, err := readDDSFull(r, data[:legacyPixelOffset])
	if err != nil {
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return parseHeader(data[:n])
		}
		return textureHeader{}, err
	}
	if (Decoder{}).Match(data[:n]) && binary.LittleEndian.Uint32(data[80:84])&ddpfFourCC != 0 && string(data[84:88]) == "DX10" {
		m, err := readDDSFull(r, data[n:])
		n += m
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return textureHeader{}, err
		}
	}
	return parseHeader(data[:n])
}

// Unlike io.ReadFull, keep a transport error delivered together with the
// final requested bytes.
func readDDSFull(r io.Reader, data []byte) (int, error) {
	n := 0
	for n < len(data) {
		count, err := r.Read(data[n:])
		n += count
		if err == io.EOF && n == len(data) {
			return n, nil
		}
		if err == io.EOF && n != 0 {
			return n, io.ErrUnexpectedEOF
		}
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

func decodeMipReader(r io.Reader, level int) (*picsetgo.Image, error) {
	seeker, size, err := seekableSize(r)
	switch {
	case err != nil:
		return nil, err
	case seeker == nil:
		return decodeForwardMip(r, level)
	case size > imagelimit.MaxBytes:
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := readTextureHeader(r)
	if err != nil {
		return nil, err
	}
	if err := h.checkMipLevel(level); err != nil {
		return nil, err
	}
	levels := h.mipLevels(int(size))
	if len(levels) <= level {
		return nil, truncatedMip(level)
	}
	mip := levels[level]
	if mip.offset != h.offset {
		if _, err := seeker.Seek(int64(mip.offset-h.offset), io.SeekCurrent); err != nil {
			return nil, err
		}
	}
	img, err := h.decodeSurface(&surfaceData{reader: r}, mip)
	if err != nil {
		return nil, mipReadError(err, level)
	}
	return h.result(img, levels, level), nil
}

// seekableSize leaves the reader at its original position. Readers for which
// seeking is unavailable, such as pipes, use the forward-only path.
func seekableSize(r io.Reader) (io.Seeker, int64, error) {
	s, ok := r.(io.Seeker)
	if !ok {
		return nil, 0, nil
	}
	start, err := s.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, 0, nil
	}
	end, err := s.Seek(0, io.SeekEnd)
	if _, restoreErr := s.Seek(start, io.SeekStart); restoreErr != nil {
		return nil, 0, restoreErr
	}
	if err != nil {
		return nil, 0, nil
	}
	return s, max(0, end-start), nil
}

func decodeForwardMip(r io.Reader, level int) (*picsetgo.Image, error) {
	if r == nil {
		return nil, errors.New("picsetgo: nil reader")
	}
	input := &io.LimitedReader{R: r, N: imagelimit.MaxBytes + 1}
	h, err := readTextureHeader(input)
	if err != nil {
		return nil, err
	}
	if err := h.checkMipLevel(level); err != nil {
		return nil, err
	}
	packed := h.mipLayout(imagelimit.MaxBytes, false)
	if len(packed) <= level {
		if _, err := finishStream(input); err != nil {
			return nil, err
		}
		return nil, truncatedMip(level)
	}
	mip := packed[level]
	skip := int64(mip.offset - h.offset)
	if n, err := io.Copy(io.Discard, io.LimitReader(input, skip)); err != nil {
		return nil, err
	} else if n != skip {
		return nil, truncatedMip(level)
	}

	var img image.Image
	var candidates bytes.Buffer
	end := h.candidateEnd(mip)
	if end != 0 {
		// The stream length distinguishes packed RGB from the legacy aligned
		// layout. Keep only the byte range of these two candidate mipmaps.
		window := end - mip.offset
		// Use a writer-only view so bytes.Buffer does not enlarge the read
		// request as it grows.
		_, err = io.CopyBuffer(struct{ io.Writer }{&candidates},
			io.LimitReader(input, int64(window)), make([]byte, min(maxReadChunk, window)))
	} else {
		img, err = h.decodeSurface(&surfaceData{reader: input}, mip)
	}
	if err != nil {
		return nil, mipReadError(err, level)
	}
	size, err := finishStream(input)
	if err != nil {
		return nil, err
	}
	levels := h.mipLevels(size)
	if len(levels) <= level {
		return nil, truncatedMip(level)
	}
	if end != 0 {
		chosen := levels[level]
		start := chosen.offset - mip.offset
		img, err = h.decodeSurface(&surfaceData{data: candidates.Bytes()[start : start+chosen.size]}, chosen)
		if err != nil {
			return nil, err
		}
	}
	return h.result(img, levels, level), nil
}

func (h textureHeader) candidateEnd(packed mipSurface) int {
	if packed.Level == 0 {
		return 0
	}
	size := h.alignedMipSize()
	if size == 0 || size > imagelimit.MaxBytes {
		return 0
	}
	aligned := h.mipLayout(int(size), true)[packed.Level]
	if aligned == packed {
		return 0
	}
	return aligned.offset + aligned.size
}

func finishStream(input *io.LimitedReader) (int, error) {
	if _, err := io.Copy(io.Discard, input); err != nil {
		return 0, err
	}
	if input.N == 0 {
		return 0, imagelimit.ErrInputTooLarge
	}
	return imagelimit.MaxBytes + 1 - int(input.N), nil
}

func mipReadError(err error, level int) error {
	if err == io.EOF || err == io.ErrUnexpectedEOF {
		return truncatedMip(level)
	}
	return err
}
