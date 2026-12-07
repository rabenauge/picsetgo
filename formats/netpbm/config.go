package netpbm

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	maxPAMHeaderLine = 64 * 1024
	maxPAMHeader     = 1024 * 1024
)

// DecodeConfig reads a P1–P7 or PFM header without allocating or decoding pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, _, err := readImportHeader(r, true)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: h.importColorModel(), Width: h.Width, Height: h.Height}, nil
}

func (h SampleHeader) import16Bit() bool {
	return h.MaxSampleValue > 255 && (h.magic == "P5" || h.magic == "P6" || h.Channels == 2)
}

func (h SampleHeader) importColorModel() color.Model {
	switch {
	case h.SampleType == "float32" || h.Channels == 4:
		return color.NRGBAModel
	case h.Channels == 2:
		if h.import16Bit() {
			return color.NRGBA64Model
		}
		return color.NRGBAModel
	case h.Channels == 1:
		if h.import16Bit() {
			return color.Gray16Model
		}
		return color.GrayModel
	default:
		if h.import16Bit() {
			return color.RGBA64Model
		}
		return color.RGBAModel
	}
}

func readImportHeader(input io.Reader, configOnly bool) (SampleHeader, *bufio.Reader, error) {
	var magic [2]byte
	if input == nil {
		return SampleHeader{}, nil, errors.New("netpbm: nil reader")
	}
	if _, err := io.ReadFull(input, magic[:]); err != nil {
		return SampleHeader{}, nil, err
	}
	if !sampledMagic(magic[:]) {
		return SampleHeader{}, nil, errors.New("invalid NetPBM magic")
	}

	kind := magic[1]
	pfm := kind == 'F' || kind == 'f'
	var pfmInput *io.LimitedReader
	if pfm {
		pfmInput = &io.LimitedReader{R: input, N: maxSampleInput - int64(len(magic))}
		input = pfmInput
	}
	r := bufio.NewReader(input)
	separator, err := r.Peek(1)
	if err != nil {
		return SampleHeader{}, nil, err
	}
	if !importSpace(separator[0], pfm) {
		return SampleHeader{}, nil, errors.New("missing NetPBM magic separator")
	}
	var h SampleHeader
	if kind == '7' {
		headerBytes := 0
		h, err = readPAMHeader(func() (string, error) {
			line, err := importPAMLine(r)
			if err != nil {
				return "", err
			}
			headerBytes += len(line)
			if headerBytes > maxPAMHeader {
				return "", errors.New("PAM header exceeds 1 MiB")
			}
			return line, nil
		}, nil, false)
	} else {
		h, err = readPNMHeader(kind, func() (string, error) { return importToken(r, pfm, configOnly && !pfm) }, pfm)
	}
	if err != nil {
		return SampleHeader{}, nil, err
	}
	if err := imagelimit.Dimensions(h.Width, h.Height); err != nil {
		return SampleHeader{}, nil, err
	}
	if h.ModeID != "plain" {
		if _, err := h.importRasterBytes(); err != nil {
			return SampleHeader{}, nil, err
		}
	}
	if h.import16Bit() && h.Channels != 1 {
		if _, err := imagelimit.Bytes(h.Width, h.Height, 8); err != nil {
			return SampleHeader{}, nil, fmt.Errorf("NetPBM output: %w", err)
		}
	}
	if pfm {
		if err := sampleGeometry(h); err != nil {
			return SampleHeader{}, nil, err
		}
		// The bytes left under the input cap must include the separator.
		if int64(h.rawBytes()) >= pfmInput.N+int64(r.Buffered()) {
			return SampleHeader{}, nil, sampleError("LIMIT_EXCEEDED", "PFM raster exceeds input limit")
		}
	}
	return h, r, nil
}

func importPAMLine(r *bufio.Reader) (string, error) {
	var line []byte
	for {
		part, err := r.ReadSlice('\n')
		if len(line)+len(part) > maxPAMHeaderLine {
			return "", errors.New("PAM header line exceeds 64 KiB")
		}
		if err == nil && len(line) == 0 {
			return string(part), nil
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return "", err
		}
		if line == nil {
			line = make([]byte, 0, maxPAMHeaderLine)
		}
		line = append(line, part...)
		if err == nil {
			return string(line), nil
		}
	}
}

func (h SampleHeader) importRasterBytes() (int, error) {
	if h.magic == "P4" {
		return imagelimit.Bytes(h.bitmapRowBytes(), h.Height)
	}
	return imagelimit.Bytes(h.Width, h.Height, h.Channels, h.sampleSize())
}

func importSpace(b byte, strict bool) bool {
	if strict {
		return sampleSpace(b)
	}
	return b <= ' '
}

func importToken(r *bufio.Reader, pfm, limitToken bool) (string, error) {
	for {
		b, err := r.Peek(1)
		if err != nil {
			return "", err
		}
		if importSpace(b[0], pfm) {
			_, _ = r.ReadByte()
			continue
		}
		if pfm || b[0] != '#' {
			break
		}
		for {
			_, err := r.ReadSlice('\n')
			if err == nil {
				break
			}
			if !errors.Is(err, bufio.ErrBufferFull) {
				return "", err
			}
		}
	}

	var smallToken [64]byte
	token := smallToken[:0]
	for {
		b, err := r.Peek(1)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		if importSpace(b[0], pfm) || (!pfm && b[0] == '#') {
			break
		}
		if limitToken && len(token) == len(smallToken) {
			return "", fmt.Errorf("NetPBM token exceeds %d bytes", len(smallToken))
		}
		c, _ := r.ReadByte()
		token = append(token, c)
	}
	return string(token), nil
}
