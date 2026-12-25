// Package fits reads FITS header/data units without decoding their samples.
package fits

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	Magic      = "SIMPLE  = "
	Block      = 2880
	maxHeaders = 8 << 20
)

// Info describes a selected image HDU. Keyword values are strings to retain
// decimal precision and repeated COMMENT and HISTORY cards.
type Info struct {
	Compression     string              `json:"compression,omitempty"`
	HDU             int                 `json:"hdu"`
	Bitpix          int                 `json:"bitpix"`
	Axes            []int               `json:"axes"`
	Channels        int                 `json:"channels"`
	BScale          float64             `json:"bscale"`
	BZero           float64             `json:"bzero"`
	Blank           *int64              `json:"blank,omitempty"`
	Keywords        map[string][]string `json:"keywords"`
	PrimaryKeywords map[string][]string `json:"primaryKeywords,omitempty"`
}

// Clone isolates a decoded image's mutable header slices and maps.
func (h Info) Clone() Info {
	clone := func(src map[string][]string) map[string][]string {
		if src == nil {
			return nil
		}
		dst := make(map[string][]string, len(src))
		for k, v := range src {
			dst[k] = slices.Clone(v)
		}
		return dst
	}
	h.Axes = slices.Clone(h.Axes)
	h.Keywords = clone(h.Keywords)
	h.PrimaryKeywords = clone(h.PrimaryKeywords)
	if h.Blank != nil {
		h.Blank = new(*h.Blank)
	}
	return h
}

type Header struct {
	Info
	tiles                       *tiles
	Offset, Size, Planes, Bytes int
	Raw, PrimaryRaw             []byte
}

func (h *Header) Value(key string) string {
	if v := h.Keywords[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

func (h *Header) integer(key string) (int, error) {
	v, err := strconv.ParseInt(h.Value(key), 10, 32)
	if err != nil || len(h.Keywords[key]) != 1 {
		return 0, fmt.Errorf("FITS: invalid or missing %s", key)
	}
	return int(v), nil
}

func (h *Header) number(key string, def float64) (float64, error) {
	v := h.Keywords[key]
	if len(v) == 0 {
		return def, nil
	}
	n, err := strconv.ParseFloat(strings.ReplaceAll(v[0], "D", "E"), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || len(v) != 1 {
		return 0, fmt.Errorf("FITS: invalid %s", key)
	}
	return n, nil
}

// A slash begins a comment only outside quoted strings. A pair of
// apostrophes inside a string denotes a single apostrophe.
func cardValue(key, card string) (string, error) {
	if key == "COMMENT" || key == "HISTORY" || card[8:10] != "= " {
		return strings.TrimSpace(card[8:]), nil
	}
	s := strings.TrimSpace(card[10:])
	if !strings.HasPrefix(s, "'") {
		value, _, _ := strings.Cut(s, "/")
		return strings.TrimSpace(value), nil
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		if s[i] == '\'' {
			if i+1 == len(s) || s[i+1] != '\'' {
				return strings.TrimRight(b.String(), " "), nil
			}
			i++
		}
		b.WriteByte(s[i])
	}
	return "", errors.New("FITS: unterminated header string")
}

func (h *Header) parse() error {
	var err error
	ext := h.Value("XTENSION")
	if h.HDU == 0 && h.Value("SIMPLE") != "T" || h.HDU > 0 && ext == "" {
		return errors.New("FITS: invalid HDU")
	}
	if h.Value("GROUPS") == "T" {
		return errors.New("FITS: random groups are unsupported")
	}
	h.Bitpix, err = h.integer("BITPIX")
	if err != nil {
		return err
	}
	switch h.Bitpix {
	case 8, 16, 32, 64, -32, -64:
		h.Bytes = max(h.Bitpix, -h.Bitpix) / 8
	default:
		return fmt.Errorf("FITS: unsupported BITPIX %d", h.Bitpix)
	}
	n, err := h.integer("NAXIS")
	if err != nil || n < 0 || n > 999 {
		return errors.New("FITS: invalid NAXIS")
	}
	elements := 1
	if n == 0 {
		elements = 0
	}
	for i := 1; i <= n; i++ {
		key := "NAXIS" + strconv.Itoa(i)
		length, err := h.integer(key)
		if err != nil || length < 0 {
			return fmt.Errorf("FITS: invalid %s", key)
		}
		if length > 0 && elements > imagelimit.MaxBytes/length {
			return imagelimit.ErrInputTooLarge
		}
		elements *= length
		h.Axes = append(h.Axes, length)
	}
	p, g := 0, 1
	if h.HDU > 0 {
		p, err = h.integer("PCOUNT")
		if err != nil || p < 0 {
			return errors.New("FITS: invalid PCOUNT")
		}
		g, err = h.integer("GCOUNT")
		if err != nil || g < 1 {
			return errors.New("FITS: invalid GCOUNT")
		}
	}
	if p > imagelimit.MaxBytes/h.Bytes/g-elements {
		return imagelimit.ErrInputTooLarge
	}
	h.Size = (elements + p) * g * h.Bytes
	if h.HDU > 0 && ext == "BINTABLE" && h.Value("ZIMAGE") == "T" {
		return h.parseTiles()
	}
	if h.HDU > 0 && ext != "IMAGE" || n < 2 || elements == 0 {
		return nil
	}
	if p != 0 || g != 1 {
		return errors.New("FITS: invalid image extension groups")
	}
	h.BScale, err = h.number("BSCALE", 1)
	if err != nil {
		return err
	}
	h.BZero, err = h.number("BZERO", 0)
	if err != nil {
		return err
	}
	if vals := h.Keywords["BLANK"]; len(vals) > 0 && h.Bitpix > 0 {
		v, err := strconv.ParseInt(vals[0], 10, 64)
		if err != nil || len(vals) != 1 {
			return errors.New("FITS: invalid BLANK")
		}
		h.Blank = &v
	}
	h.Channels = 1
	h.Planes = elements / h.Axes[0] / h.Axes[1]
	// Three planes commonly represent RGB. An explicitly identified
	// spectral or time axis must keep its individual planes.
	if n == 3 && h.Axes[2] == 3 {
		switch strings.ToUpper(h.Value("CTYPE3")) {
		case "", "RGB", "COLOR", "COLOUR":
			h.Channels, h.Planes = 3, 1
		}
	}
	return nil
}

// Scanner leaves the reader at the first sample after each Next call.
type Scanner struct {
	R                            io.Reader
	index, offset, skip, headers int
	primary                      Info
	primaryRaw                   []byte
}

func (s *Scanner) Next() (Header, error) {
	h := Header{Info: Info{HDU: s.index, Keywords: make(map[string][]string)}}
	if s.R == nil {
		return h, io.ErrUnexpectedEOF
	}
	if s.skip != 0 {
		if seek, ok := s.R.(io.Seeker); ok {
			if _, err := seek.Seek(int64(s.skip), io.SeekCurrent); err != nil {
				return h, err
			}
		} else if _, err := io.CopyN(io.Discard, s.R, int64(s.skip)); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return h, err
		}
		s.offset += s.skip
	}
	var buf [Block]byte
	for {
		if s.headers+Block > maxHeaders {
			return h, errors.New("FITS: header limit exceeded")
		}
		if _, err := io.ReadFull(s.R, buf[:]); err != nil {
			if err == io.EOF && len(h.Raw) > 0 {
				return h, io.ErrUnexpectedEOF
			}
			return h, err
		}
		s.headers += Block
		s.offset += Block
		h.Raw = append(h.Raw, buf[:]...)
		for i := 0; i < Block; i += 80 {
			for _, b := range buf[i : i+80] {
				if b < 32 || b > 126 {
					return h, errors.New("FITS: non-ASCII header card")
				}
			}
			card := string(buf[i : i+80])
			key := strings.TrimSpace(card[:8])
			if len(h.Raw) == Block && i == 0 {
				if s.index == 0 && !strings.HasPrefix(card, Magic) || s.index > 0 && !strings.HasPrefix(card, "XTENSION= ") {
					return h, errors.New("FITS: invalid HDU signature")
				}
			}
			if key == "END" {
				if err := h.parse(); err != nil {
					return h, err
				}
				h.Offset = s.offset
				if h.Size > imagelimit.MaxBytes-h.Offset {
					return h, imagelimit.ErrInputTooLarge
				}
				s.skip = (h.Size + Block - 1) / Block * Block
				if s.index == 0 {
					s.primary, s.primaryRaw = h.Info, h.Raw
				} else {
					h.PrimaryKeywords, h.PrimaryRaw = s.primary.Keywords, s.primaryRaw
				}
				s.index++
				return h, nil
			}
			if key == "" {
				continue
			}
			v, err := cardValue(key, card)
			if err != nil {
				return h, err
			}
			h.Keywords[key] = append(h.Keywords[key], v)
		}
	}
}

// Select locates a native HDU index, or the first 2D image for -1.
func Select(r io.Reader, index int) (Header, error) {
	if index < -1 {
		return Header{}, errors.New("FITS: negative HDU index")
	}
	s := Scanner{R: r}
	for {
		h, err := s.Next()
		if err == io.EOF {
			return h, errors.New("FITS: no matching image HDU")
		}
		if err != nil {
			return h, err
		}
		if index == h.HDU || index == -1 && h.Planes > 0 {
			if h.Planes == 0 {
				return h, errors.New("FITS: HDU contains no 2D image")
			}
			return h, nil
		}
	}
}
