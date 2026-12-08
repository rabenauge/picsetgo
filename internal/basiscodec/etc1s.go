// ETC1S decoding adapted for Go from the Basis Universal transcoder.
// Copyright (C) 2019-2026 Binomial LLC. Licensed under Apache-2.0.
// See LICENSE and NOTICE in this directory.

package basiscodec

import (
	"errors"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

type etcPalette [4][4]byte

func etcEndpoints(data []byte, count int) ([]etcPalette, error) {
	r := etcBits{data: data}
	models := [3]*etcHuffman{r.requiredTable(), r.requiredTable(), r.requiredTable()}
	intensityModel := r.requiredTable()
	grayscale := r.read(1) != 0
	if r.err != nil {
		return nil, r.err
	}

	out := make([]etcPalette, count)
	color := [3]int{16, 16, 16}
	intensity := 0
	for i := range out {
		delta := r.symbol(intensityModel)
		if delta > 7 {
			return nil, errors.New("invalid ETC1S intensity delta")
		}
		intensity = (intensity + delta) & 7
		for c, prev := range color {
			if grayscale && c != 0 {
				color[c] = color[0]
				continue
			}
			m := 0
			switch {
			case prev > 21:
				m = 2
			case prev > 9:
				m = 1
			}
			delta := r.symbol(models[m])
			if delta > 31 {
				return nil, errors.New("invalid ETC1S color delta")
			}
			color[c] = (prev + delta) & 31
		}
		if r.err != nil {
			return nil, r.err
		}
		// An ETC1S block uses the same differential endpoint and intensity for
		// both halves. This selector pattern puts linear indices 0,1,2,3 in
		// each row (ETC1 bit patterns 3,2,0,1), yielding the complete palette.
		block := [8]byte{byte(color[0] << 3), byte(color[1] << 3), byte(color[2] << 3),
			byte(intensity<<5 | intensity<<2 | 2), 0x00, 0xff, 0xf0, 0x0f}
		var pixels [16][4]byte
		texturemobile.ETC1.DecodeETCBlock(block[:], &pixels)
		copy(out[i][:], pixels[:4])
	}
	return out, nil
}

func etcSelectors(data []byte, count int) ([][4]byte, error) {
	r := etcBits{data: data}
	if r.read(1) != 0 || r.read(1) != 0 {
		return nil, errors.New("ETC1S global and hybrid selector codebooks are unsupported")
	}
	raw := r.read(1) != 0
	var model *etcHuffman
	if !raw {
		model = r.table()
		if count > 1 && model == nil {
			return nil, errETCTable
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	out := make([][4]byte, count)
	for i := range out {
		for y := range 4 {
			if raw || i == 0 {
				out[i][y] = byte(r.read(8))
			} else {
				delta := r.symbol(model)
				if delta > 255 {
					return nil, errors.New("invalid ETC1S selector delta")
				}
				out[i][y] = out[i-1][y] ^ byte(delta)
			}
		}
		if r.err != nil {
			return nil, r.err
		}
	}
	return out, nil
}

type etcCodebooks struct {
	endpoints                        []etcPalette
	selectors                        [][4]byte
	prediction, delta, selector, run *etcHuffman
	historySize                      int
}

// DecodeETC1S decodes an independently coded 2D ETC1S RGB slice and optional
// alpha slice, using the local codebooks and entropy tables shared by its file.
func DecodeETC1S(w, h, endpointCount, selectorCount int, endpoints, selectors, tables, rgb, alpha []byte) (*image.NRGBA, error) {
	if err := imagelimit.Dimensions(w, h); err != nil {
		return nil, err
	}
	if endpointCount <= 0 || endpointCount > 65535 || selectorCount <= 0 || selectorCount > 65535 {
		return nil, errors.New("invalid or absent local ETC1S codebooks")
	}
	if len(rgb) == 0 {
		return nil, errors.New("empty ETC1S RGB slice")
	}
	var cb etcCodebooks
	var err error
	cb.endpoints, err = etcEndpoints(endpoints, endpointCount)
	if err != nil {
		return nil, fmt.Errorf("ETC1S endpoints: %w", err)
	}
	cb.selectors, err = etcSelectors(selectors, selectorCount)
	if err != nil {
		return nil, fmt.Errorf("ETC1S selectors: %w", err)
	}
	r := etcBits{data: tables}
	cb.prediction, cb.delta, cb.selector, cb.run = r.requiredTable(), r.requiredTable(), r.requiredTable(), r.requiredTable()
	cb.historySize = r.read(13)
	if r.err != nil {
		return nil, fmt.Errorf("ETC1S slice tables: %w", r.err)
	}
	if cb.historySize == 0 {
		return nil, errors.New("invalid ETC1S selector history size")
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	if err := cb.decodeSlice(out, rgb, false); err != nil {
		return nil, fmt.Errorf("ETC1S RGB slice: %w", err)
	}
	if len(alpha) != 0 {
		if err := cb.decodeSlice(out, alpha, true); err != nil {
			return nil, fmt.Errorf("ETC1S alpha slice: %w", err)
		}
	}
	return out, nil
}

// Each predictor symbol describes a 2x2 group of blocks. The bottom two
// predictors are saved until the next scanline.
type etcPredictors struct {
	bottom                []byte
	last, remaining, bits int
}

func (p *etcPredictors) next(r *etcBits, model *etcHuffman, x, y, groups int) int {
	if x&1 == 0 {
		if y&1 == 0 {
			if p.remaining == 0 {
				sym := r.symbol(model)
				switch {
				case sym < 256:
					p.last = sym
				case sym == 256:
					p.remaining = r.vlc(4, groups) + 2
				default:
					r.err = errors.New("invalid ETC1S endpoint predictor")
				}
			} else {
				p.remaining--
			}
			p.bits = p.last
			p.bottom[x/2] = byte(p.bits >> 4)
		} else {
			p.bits = int(p.bottom[x/2])
		}
	}
	pred := p.bits & 3
	p.bits >>= 2
	return pred
}

// Literal selectors enter a ring in the back half of the history. A hit
// swaps the entry with its parent at index/2, gradually promoting it. Runs
// select the entry at index zero. Each slice starts with a zeroed history.
type etcSelectorHistory struct {
	entries          []uint16
	rover, remaining int
}

func (h *etcSelectorHistory) next(r *etcBits, cb *etcCodebooks, blocksLeft int) int {
	count := len(cb.selectors)
	sym := count
	if h.remaining > 0 {
		h.remaining--
	} else {
		sym = r.symbol(cb.selector)
		if sym == count+len(h.entries) {
			run := r.symbol(cb.run)
			if run == 63 {
				run = r.vlc(7, blocksLeft)
			} else if run > 63 {
				r.err = errors.New("invalid ETC1S selector run symbol")
				return 0
			}
			run += 3
			if run > blocksLeft {
				r.err = errors.New("ETC1S selector run exceeds slice")
				return 0
			}
			h.remaining = run - 1
			sym = count
		}
	}
	if sym < count {
		h.entries[h.rover] = uint16(sym)
		h.rover++
		if h.rover == len(h.entries) {
			h.rover = len(h.entries) / 2
		}
		return sym
	}
	index := sym - count
	if index >= len(h.entries) {
		r.err = errors.New("invalid ETC1S selector history index")
		return 0
	}
	value := h.entries[index]
	h.entries[index], h.entries[index/2] = h.entries[index/2], value
	return int(value)
}

func (cb *etcCodebooks) decodeSlice(out *image.NRGBA, data []byte, alpha bool) error {
	r := etcBits{data: data}
	width, height := out.Rect.Dx(), out.Rect.Dy()
	nx, ny := (width+3)/4, (height+3)/4
	groups := ((nx + 1) / 2) * ((ny + 1) / 2)
	blocksLeft := nx * ny
	predictors := etcPredictors{bottom: make([]byte, (nx+1)/2)}
	history := etcSelectorHistory{entries: make([]uint16, cb.historySize), rover: cb.historySize / 2}
	above := make([]uint16, nx)
	previous := 0
	for y := range ny {
		aboveLeft := 0
		for x := range nx {
			pred := predictors.next(&r, cb.prediction, x, y, groups)
			endpoint := previous
			switch pred {
			case 0:
				if x == 0 {
					return errors.New("ETC1S left predictor on first column")
				}
			case 1:
				if y == 0 {
					return errors.New("ETC1S upper predictor on first row")
				}
				endpoint = int(above[x])
			case 2:
				if y == 0 || x == 0 {
					return errors.New("ETC1S upper-left predictor on image edge")
				}
				endpoint = aboveLeft
			case 3:
				delta := r.symbol(cb.delta)
				if delta >= len(cb.endpoints) {
					return errors.New("invalid ETC1S endpoint delta")
				}
				endpoint += delta
				if endpoint >= len(cb.endpoints) {
					endpoint -= len(cb.endpoints)
				}
			}
			aboveLeft, above[x], previous = int(above[x]), uint16(endpoint), endpoint
			sel := history.next(&r, cb, blocksLeft)
			if r.err != nil {
				return r.err
			}
			blocksLeft--
			writeETCBlock(out, x*4, y*4, &cb.endpoints[endpoint], cb.selectors[sel], alpha)
		}
	}
	if predictors.remaining != 0 {
		return errors.New("ETC1S predictor run exceeds slice")
	}
	return nil
}

func writeETCBlock(out *image.NRGBA, x, y int, palette *etcPalette, selectors [4]byte, alpha bool) {
	for dy := range min(4, out.Rect.Dy()-y) {
		dst := out.Pix[(y+dy)*out.Stride+x*4:]
		row := selectors[dy]
		for dx := range min(4, out.Rect.Dx()-x) {
			c := palette[row&3]
			if alpha {
				// Basis stores the alpha plane in the ETC1 green channel.
				dst[4*dx+3] = c[1]
			} else {
				copy(dst[4*dx:], c[:])
			}
			row >>= 2
		}
	}
}
