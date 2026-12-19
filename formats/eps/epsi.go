package eps

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"strconv"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type epsiPreview struct {
	scanner      *bufio.Scanner
	depth, lines int
}

// DSC comments may use CR, LF or CRLF line endings.
func splitLine(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		end := i + 1
		if data[i] == '\r' {
			if end == len(data) && !atEOF {
				return 0, nil, nil
			}
			if end < len(data) && data[end] == '\n' {
				end++
			}
		}
		return end, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func readEPSI(src *io.SectionReader) (preview, error) {
	s := bufio.NewScanner(src)
	s.Split(splitLine)
	if !s.Scan() || !hasEPSFHeader(s.Bytes()) {
		if err := s.Err(); err != nil {
			return preview{}, err
		}
		return preview{}, errNotEPS
	}
	// Only inspect the leading comments. A preview in the program, a data
	// block or an included document does not belong to this EPS.
	for s.Scan() {
		line := bytes.TrimSpace(s.Bytes())
		if len(line) == 0 {
			continue
		}
		if args, ok := bytes.CutPrefix(line, []byte("%%BeginPreview:")); ok {
			return parsePreviewHeader(s, args)
		}
		if line[0] != '%' || bytes.HasPrefix(line, []byte("%%Begin")) || bytes.HasPrefix(line, []byte("%%EOF")) {
			break
		}
	}
	if err := s.Err(); err != nil {
		return preview{}, err
	}
	return preview{}, ErrNoPreview
}

func parsePreviewHeader(s *bufio.Scanner, args []byte) (preview, error) {
	fields := bytes.Fields(args)
	if len(fields) != 4 {
		return preview{}, errors.New("eps: invalid EPSI preview header")
	}
	var values [4]int
	for i, field := range fields {
		n, err := strconv.Atoi(string(field))
		if err != nil || n <= 0 {
			return preview{}, errors.New("eps: invalid EPSI preview dimensions, depth or line count")
		}
		values[i] = n
	}
	w, h, depth, lines := values[0], values[1], values[2], values[3]
	if err := imagelimit.Dimensions(w, h); err != nil {
		return preview{}, err
	}
	switch depth {
	case 1, 2, 4, 8:
	default:
		return preview{}, fmt.Errorf("eps: unsupported EPSI depth %d", depth)
	}
	return preview{config: image.Config{Width: w, Height: h, ColorModel: color.GrayModel}, epsi: &epsiPreview{s, depth, lines}}, nil
}

func (p *epsiPreview) decode(cfg image.Config) (image.Image, error) {
	// Each row starts on a byte boundary. Comment line breaks can occur
	// anywhere between bytes, including in the middle of a row.
	stride := (cfg.Width*p.depth + 7) / 8
	size := stride * cfg.Height
	var packed []byte
	s := p.scanner
	lines := 0
	for s.Scan() {
		comment := bytes.TrimSpace(s.Bytes())
		if bytes.Equal(comment, []byte("%%EndPreview")) {
			if len(packed) != size || lines != p.lines {
				return nil, errors.New("incorrect raster size or line count")
			}
			return p.unpack(cfg, packed, stride), nil
		}
		line, ok := bytes.CutPrefix(comment, []byte("%"))
		if !ok {
			return nil, errors.New("expected hexadecimal comment")
		}
		// ps2epsi can insert empty comments after 40-byte chunks.
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		lines++
		if lines > p.lines {
			return nil, errors.New("excess preview lines")
		}
		for field := range bytes.FieldsSeq(line) {
			if len(field) > 2*(size-len(packed)) {
				return nil, errors.New("excess raster data")
			}
			var err error
			packed, err = hex.AppendDecode(packed, field)
			if err != nil {
				return nil, err
			}
		}
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	return nil, errors.New("missing %%EndPreview")
}

func (p *epsiPreview) unpack(cfg image.Config, packed []byte, stride int) image.Image {
	// EPSI stores ink coverage, with zero meaning white.
	img := image.NewGray(image.Rect(0, 0, cfg.Width, cfg.Height))
	mask := byte(1<<p.depth - 1)
	for y := range cfg.Height {
		row := packed[y*stride:][:stride]
		for x := range cfg.Width {
			bit := x * p.depth
			sample := (row[bit/8] >> (8 - p.depth - bit%8)) & mask
			img.Pix[y*img.Stride+x] = 255 - sample*(255/mask)
		}
	}
	return img
}
