package fits

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

var errTile = errors.New("FITS: invalid compressed image table")

type column struct{ off, width int }
type tiles struct {
	row, heap, tw, th, depth, block, bytepix int
	data, fallback, scale, zero              column
	quant                                    string
	seed                                     int
	blank                                    int64
}

// The physical BINTABLE size controls HDU traversal. Parse the logical
// image separately to keep the same limits and axis conventions as IMAGE.
func (h *Header) parseTiles() error {
	if len(h.Axes) != 2 || h.Bitpix != 8 || h.Axes[0] < 8 || h.Axes[0] > 65536 || h.Axes[1] < 1 {
		return errTile
	}
	t := &tiles{row: h.Axes[0], heap: h.Axes[0] * h.Axes[1], block: 32, depth: 1, blank: math.MinInt64}
	if h.Value("THEAP") != "" {
		v, err := h.integer("THEAP")
		if err != nil || v < t.heap || v > h.Size {
			return errTile
		}
		t.heap = v
	}
	logical := Header{Info: Info{Keywords: maps.Clone(h.Keywords)}}
	logical.Keywords["SIMPLE"] = []string{"T"}
	delete(logical.Keywords, "XTENSION")
	logical.Keywords["BITPIX"] = h.Keywords["ZBITPIX"]
	logical.Keywords["NAXIS"] = h.Keywords["ZNAXIS"]
	n, err := h.integer("ZNAXIS")
	if err != nil || n < 2 || n > 999 {
		return errTile
	}
	for i := 1; i <= n; i++ {
		key := "NAXIS" + strconv.Itoa(i)
		logical.Keywords[key] = h.Keywords["Z"+key]
	}
	if err := logical.parse(); err != nil {
		return err
	}
	if logical.Planes < 1 {
		return errTile
	}
	rows := 1
	for i, length := range logical.Axes {
		key := "ZTILE" + strconv.Itoa(i+1)
		step := 1
		if i == 0 {
			step = length
		}
		if h.Value(key) != "" {
			step, err = h.integer(key)
			if err != nil || step <= 0 {
				return errTile
			}
			step = min(step, length)
		}
		switch i {
		case 0:
			t.tw = step
		case 1:
			t.th = step
		case 2:
			t.depth = step
		default:
			if step != 1 {
				return errors.New("FITS: tile spans higher dimensions")
			}
		}
		rows *= 1 + (length-1)/step
	}
	if rows != h.Axes[1] {
		return errTile
	}
	count, err := h.integer("TFIELDS")
	if err != nil || count < 1 || count > 999 {
		return errTile
	}
	off := 0
	for i := 1; i <= count; i++ {
		suffix := strconv.Itoa(i)
		form := strings.TrimPrefix(h.Value("TFORM"+suffix), "1")
		form, _, _ = strings.Cut(form, "(")
		var width int
		switch form {
		case "PB", "D", "K":
			width = 8
		case "QB":
			width = 16
		case "E", "J":
			width = 4
		default:
			return fmt.Errorf("FITS: unsupported tile column %q", form)
		}
		col := column{off, width}
		name := h.Value("TTYPE" + suffix)
		switch name {
		case "COMPRESSED_DATA", "GZIP_COMPRESSED_DATA":
			if form != "PB" && form != "QB" {
				return errTile
			}
			if name == "COMPRESSED_DATA" {
				t.data = col
			} else {
				t.fallback = col
			}
		case "ZSCALE", "ZZERO":
			if form != "D" && form != "E" {
				return errTile
			}
			if name == "ZSCALE" {
				t.scale = col
			} else {
				t.zero = col
			}
		}
		off += width
	}
	if off != t.row || t.data.width == 0 {
		return errTile
	}
	t.bytepix = logical.Bytes
	if logical.Bitpix < 0 {
		t.bytepix = 4
	}
	for i := 1; i <= 99; i++ {
		k := strconv.Itoa(i)
		name := h.Value("ZNAME" + k)
		if name != "BLOCKSIZE" && name != "BYTEPIX" {
			continue
		}
		value, err := h.integer("ZVAL" + k)
		if err != nil || value < 1 {
			return errTile
		}
		if name == "BLOCKSIZE" {
			t.block = value
		} else {
			t.bytepix = value
		}
	}
	if logical.Bitpix < 0 && t.scale.width > 0 {
		if t.zero.width == 0 {
			return errTile
		}
		t.quant = h.Value("ZQUANTIZ")
		switch t.quant {
		case "", "NO_DITHER":
			t.quant = "NO_DITHER"
		case "SUBTRACTIVE_DITHER_1", "SUBTRACTIVE_DITHER_2":
			t.seed, err = h.integer("ZDITHER0")
			if err != nil || t.seed < 1 || t.seed > 10000 {
				return errTile
			}
		default:
			return fmt.Errorf("FITS: unsupported quantization %q", t.quant)
		}
		if h.Value("ZBLANK") != "" {
			v, err := h.integer("ZBLANK")
			if err != nil {
				return errTile
			}
			t.blank = int64(v)
		}
	}
	h.Compression = h.Value("ZCMPTYPE")
	switch h.Compression {
	case "RICE_1", "RICE_ONE", "GZIP_1", "GZIP_2":
	default:
		return fmt.Errorf("FITS: unsupported tile compression %q", h.Compression)
	}
	h.tiles = t
	h.Bitpix, h.Bytes, h.Axes, h.Planes, h.Channels = logical.Bitpix, logical.Bytes, logical.Axes, logical.Planes, logical.Channels
	h.BScale, h.BZero, h.Blank = logical.BScale, logical.BZero, logical.Blank
	return nil
}

func (c column) descriptor(row []byte) (uint64, uint64) {
	d := row[c.off:]
	if c.width == 16 {
		return binary.BigEndian.Uint64(d), binary.BigEndian.Uint64(d[8:])
	}
	return uint64(binary.BigEndian.Uint32(d)), uint64(binary.BigEndian.Uint32(d[4:]))
}
func (c column) number(row []byte) float64 {
	if c.width == 8 {
		return math.Float64frombits(binary.BigEndian.Uint64(row[c.off:]))
	}
	return float64(math.Float32frombits(binary.BigEndian.Uint32(row[c.off:])))
}

// ReadTiles reads only the table rows intersecting the requested plane.
func (h Header) ReadTiles(r io.ReaderAt, plane int, dst []byte) error {
	t := h.tiles
	w, height := h.Axes[0], h.Axes[1]
	nz := 1
	if len(h.Axes) > 2 {
		nz = h.Axes[2]
	}
	perLayer := (1 + (w-1)/t.tw) * (1 + (height-1)/t.th)
	row := make([]byte, t.row)
	for c := 0; c < h.Channels; {
		z := plane*h.Channels + c
		layer := z/nz*(1+(nz-1)/t.depth) + (z%nz)/t.depth
		start := (z % nz) % t.depth
		depth := min(t.depth, nz-(z%nz-start))
		take := min(depth-start, h.Channels-c)
		idx := layer * perLayer
		for y := 0; y < height; y += t.th {
			for x := 0; x < w; x += t.tw {
				dx, dy := min(w-x, t.tw), min(height-y, t.th)
				if _, err := r.ReadAt(row, int64(h.Offset+idx*t.row)); err != nil {
					return err
				}
				data, err := h.tile(r, row, idx, dx*dy*depth)
				if err != nil {
					return fmt.Errorf("FITS tile %d: %w", idx, err)
				}
				for k := range take {
					for j := range dy {
						from := ((k+start)*dy + j) * dx * h.Bytes
						to := (((c+k)*height+y+j)*w + x) * h.Bytes
						copy(dst[to:to+dx*h.Bytes], data[from:from+dx*h.Bytes])
					}
				}
				idx++
			}
		}
		c += take
	}
	return nil
}

func (h Header) tile(r io.ReaderAt, row []byte, idx, n int) ([]byte, error) {
	t := h.tiles
	length, offset := t.data.descriptor(row)
	mode := h.Compression
	quant := t.quant != ""
	if length == 0 && t.fallback.width > 0 {
		length, offset = t.fallback.descriptor(row)
		mode, quant = "GZIP_1", false
	}
	width := h.Bytes
	if quant {
		width = 4
	}
	heap := uint64(h.Size - t.heap)
	if length == 0 || offset > heap || length > heap-offset || length > uint64(n*width)*4+65536 {
		return nil, errTile
	}
	src := io.NewSectionReader(r, int64(h.Offset+t.heap)+int64(offset), int64(length))
	var data []byte
	if mode == "RICE_1" || mode == "RICE_ONE" {
		if width != t.bytepix || h.Bitpix < 0 && !quant {
			return nil, errTile
		}
		buf, err := imagelimit.ReadInput(src)
		if err != nil {
			return nil, err
		}
		data, err = rice(buf, n, width, t.block)
		if err != nil {
			return nil, err
		}
	} else {
		z, err := gzip.NewReader(src)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		size := n * width
		data, err = io.ReadAll(io.LimitReader(z, int64(size)+1))
		if err != nil {
			return nil, err
		}
		if len(data) != size {
			return nil, errTile
		}
		if mode == "GZIP_2" && width > 1 {
			shuffled := bytes.Clone(data)
			for i := range n {
				for j := range width {
					data[i*width+j] = shuffled[j*n+i]
				}
			}
		}
	}
	if !quant {
		return data, nil
	}
	return h.unquantize(row, idx, data), nil
}

// FITS 4.0 section 10.2.1 and Appendix I define the repeatable dither sequence.
var randomTable = sync.OnceValue(func() []float32 {
	v := make([]float32, 10000)
	seed := int64(1)
	for i := range v {
		seed = seed * 16807 % 2147483647
		v[i] = float32(float64(seed) / 2147483647)
	}
	return v
})

func (h Header) unquantize(row []byte, idx int, data []byte) []byte {
	t := h.tiles
	scale, zero := t.scale.number(row), t.zero.number(row)
	rnd := randomTable()
	seed := (idx + t.seed - 1 + len(rnd)) % len(rnd)
	pos := int(rnd[seed] * 500)
	out := make([]byte, 0, len(data)/4*h.Bytes)
	for i := 0; i < len(data); i += 4 {
		raw := int32(binary.BigEndian.Uint32(data[i:]))
		v := float64(raw)
		if t.seed != 0 {
			v += 0.5 - float64(rnd[pos])
			pos++
			if pos == len(rnd) {
				seed = (seed + 1) % len(rnd)
				pos = int(rnd[seed] * 500)
			}
		}
		v = v*scale + zero
		if int64(raw) == t.blank {
			v = math.NaN()
		} else if t.quant == "SUBTRACTIVE_DITHER_2" && raw == -2147483646 {
			v = 0
		}
		if h.Bytes == 4 {
			out = binary.BigEndian.AppendUint32(out, math.Float32bits(float32(v)))
		} else {
			out = binary.BigEndian.AppendUint64(out, math.Float64bits(v))
		}
	}
	return out
}
