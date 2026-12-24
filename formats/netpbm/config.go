package netpbm

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	maxPAMHeaderLine = 64 * 1024
	maxTextHeader    = 1024 * 1024
)

// DecodeConfig reads a P1–P7, PFM or PHM header without allocating or decoding pixels.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, _, err := readImportHeader(r, true, nil)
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
	case h.floating() || h.Channels == 4:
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

// ReadHeader returns the sample layout and comments before the raster.
// It may buffer part of the raster, but does not require or decode pixels.
func ReadHeader(r io.Reader) (SampleHeader, []string, error) {
	comments := headerComments{collect: true}
	h, _, err := readImportHeader(r, true, &comments)
	if err != nil {
		return SampleHeader{}, nil, err
	}
	return h, comments.values, nil
}

type headerComments struct {
	collect bool
	values  []string
	size    int64
}

func (c *headerComments) add(line string) {
	_, text, _ := strings.Cut(line, "#")
	text = strings.TrimRight(text, "\r\n")
	c.size += 64 + 4*int64(len(text))
	if c.collect {
		if !utf8.ValidString(text) {
			text = latinSample([]byte(text))
		}
		c.values = append(c.values, text)
	}
}

func readImportHeader(input io.Reader, configOnly bool, comments *headerComments) (SampleHeader, *bufio.Reader, error) {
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
	floating := floatMagic(kind)
	// Bound comment storage, including on streams without a raster.
	// PFM has no comments and keeps its original input limit.
	headerLimit := maxTextHeader
	if kind == 'F' || kind == 'f' {
		headerLimit = maxSampleInput - len(magic)
	}
	var limited *io.LimitedReader
	if floating || comments != nil {
		limited = &io.LimitedReader{R: input, N: int64(headerLimit)}
		input = limited
	}
	var comment func(string)
	if comments != nil {
		comment = comments.add
	}
	r := bufio.NewReader(input)
	separator, err := r.Peek(1)
	if err != nil {
		return SampleHeader{}, nil, err
	}
	if !importSpace(separator[0], floating) {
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
			if headerBytes > maxTextHeader {
				return "", errors.New("PAM header exceeds 1 MiB")
			}
			return line, nil
		}, comment, false)
	} else {
		h, err = readPNMHeader(kind, func() (string, error) { return importToken(r, kind, configOnly && !floating, comment) }, floating)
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
	if floating {
		if err := sampleGeometry(h); err != nil {
			return SampleHeader{}, nil, err
		}
		// A config probe may end at the scale. Reserve room for at least
		// one separator byte. The full decoder checks the actual raster.
		h.offset = len(magic) + headerLimit - int(limited.N) - r.Buffered()
		if h.rawBytes() >= maxSampleInput-h.offset {
			return SampleHeader{}, nil, sampleError("LIMIT_EXCEEDED", h.floatName()+" raster exceeds input limit")
		}
	}
	if comments != nil {
		h.MetadataBytes = comments.size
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

func importToken(r *bufio.Reader, kind byte, limitToken bool, comment func(string)) (string, error) {
	strict := floatMagic(kind)
	pfm := kind == 'F' || kind == 'f'
	for {
		b, err := r.Peek(1)
		if err != nil {
			return "", err
		}
		if importSpace(b[0], strict) {
			_, _ = r.ReadByte()
			continue
		}
		if pfm || b[0] != '#' {
			break
		}
		if comment != nil {
			line, err := r.ReadString('\n')
			if err != nil {
				return "", err
			}
			comment(line)
			continue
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
		if importSpace(b[0], strict) || (!pfm && b[0] == '#') {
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
