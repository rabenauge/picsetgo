package jpeg2000

import (
	"bytes"
	"encoding/binary"
	"image"
	"runtime"
	"sync"
)

// lossless handles a single origin-aligned tile with one complete layer,
// one precinct per resolution and standard 64x64 MQ blocks. Inspect has
// already checked the full workspace. Validate all packet boundaries before
// allocating coefficient planes. A nil result selects the general decoder.
func (h Header) lossless(data []byte, reduce int) image.Image {
	if !h.standard || h.BitDepth != 8 || h.YCbCr || (h.Components != 1 && h.Components != 3) ||
		reduce < 0 || reduce >= h.resolutions || h.resolutions > 9 ||
		max(h.Width, h.Height) > 32768 || min(h.Width, h.Height) < 1<<(h.resolutions-1) {
		return nil
	}
	packets, qcd, mct := h.losslessTile(codestream(data))
	if packets == nil {
		return nil
	}
	levels := h.resolutions - reduce
	width, height := h.resolutionSize(levels - 1)
	if width<<reduce != h.Width || height<<reduce != h.Height {
		return nil
	}
	n := width * height
	blocks := make([]codeBlock, 0, n*h.Components/(64*64))
	for r := 0; r < h.resolutions; r++ {
		w, rows := h.resolutionSize(r)
		for c := range h.Components {
			var ok bool
			blocks, packets, ok = readPacket(blocks, packets, w, rows, width, c*n, r, qcd, r < levels)
			if !ok {
				return nil
			}
		}
	}
	if len(packets) != 0 {
		return nil
	}

	samples := make([]int32, n*h.Components)
	decodeBlocks(blocks, samples, width)
	tmp := make([]int32, max(width, height))
	for c := range h.Components {
		plane := samples[c*n : (c+1)*n]
		for r := 1; r < levels; r++ {
			w, height := h.resolutionSize(r)
			for y := range height {
				inverse53(plane[y*width:], 1, tmp[:w])
			}
			for x := range w {
				inverse53(plane[x:], width, tmp[:height])
			}
		}
	}

	return renderLossless(samples, width, height, h.Components, mct)
}

func decodeBlocks(blocks []codeBlock, samples []int32, stride int) {
	// Blocks occupy disjoint rectangles in the packed wavelet planes. Reuse
	// the same flags for a worker's entire share of the image.
	workers := min(4, runtime.GOMAXPROCS(0), 1+len(blocks)/64)
	var wg sync.WaitGroup
	decode := func(worker int) {
		var scratch blockDecoder
		for i := worker; i < len(blocks); i += workers {
			scratch.decode(blocks[i], samples[blocks[i].offset:], stride)
		}
	}
	for i := 1; i < workers; i++ {
		wg.Go(func() { decode(i) })
	}
	decode(0)
	wg.Wait()
}

func renderLossless(samples []int32, width, height, components int, mct bool) image.Image {
	n := width * height
	rect := image.Rect(0, 0, width, height)
	if components == 1 {
		out := image.NewGray(rect)
		for i, v := range samples {
			out.Pix[i] = levelShift(v)
		}
		return out
	}
	out := image.NewNRGBA(rect)
	for i := range n {
		r, g, b := samples[i], samples[n+i], samples[2*n+i]
		if mct {
			y, u, v := r, g, b
			g = y - ((u + v) >> 2)
			r, b = g+v, g+u
		}
		p := out.Pix[4*i : 4*i+4]
		p[0], p[1], p[2], p[3] = levelShift(r), levelShift(g), levelShift(b), 255
	}
	return out
}

func levelShift(v int32) byte { return byte(min(255, max(0, v+128))) }

func (h Header) resolutionSize(r int) (int, int) {
	scale := 1 << (h.resolutions - 1 - r)
	return (h.Width + scale - 1) / scale, (h.Height + scale - 1) / scale
}

// Invert the reversible 5/3 lifting steps with symmetric extension at
// both ends. The low band has one extra sample for odd lengths.
func inverse53(p []int32, stride int, tmp []int32) {
	lo, hi := (len(tmp)+1)/2, len(tmp)/2
	for i := range lo {
		a, b := p[(lo+max(i-1, 0))*stride], p[(lo+min(i, hi-1))*stride]
		tmp[2*i] = p[i*stride] - ((a + b + 2) >> 2)
	}
	for i := range hi {
		tmp[2*i+1] = p[(lo+i)*stride] + ((tmp[2*i] + tmp[2*min(i+1, lo-1)]) >> 1)
	}
	for i, v := range tmp {
		p[i*stride] = v
	}
}

func (h Header) losslessTile(cs []byte) (packets, qcd []byte, mct bool) {
	be := binary.BigEndian
	size := 42 + 3*h.Components
	if len(cs) < size || !bytes.HasPrefix(cs, []byte(J2KSignature)) ||
		int(be.Uint16(cs[4:])) != size-4 || be.Uint16(cs[6:]) != 0 ||
		be.Uint32(cs[8:]) != uint32(h.Width) || be.Uint32(cs[12:]) != uint32(h.Height) ||
		be.Uint64(cs[16:]) != 0 || be.Uint64(cs[24:]) != be.Uint64(cs[8:]) ||
		be.Uint64(cs[32:]) != 0 || int(be.Uint16(cs[40:])) != h.Components {
		return nil, nil, false
	}
	for i := 42; i < size; i += 3 {
		if string(cs[i:i+3]) != "\x07\x01\x01" {
			return nil, nil, false
		}
	}
	cs = cs[size:]
	// LRCP, one layer, optional reversible color transform, 5/3 filter.
	if len(cs) < 14 || string(cs[:8]) != "\xff\x52\x00\x0c\x00\x00\x00\x01" ||
		cs[8] > 1 || (cs[8] == 1 && h.Components != 3) || int(cs[9]) != h.resolutions-1 ||
		string(cs[10:14]) != "\x04\x04\x00\x01" {
		return nil, nil, false
	}
	mct = cs[8] == 1
	cs = cs[14:]
	// No quantization, two guard bits and one exponent per subband.
	size = 6 + 3*(h.resolutions-1)
	if len(cs) < size || be.Uint16(cs) != 0xff5c || int(be.Uint16(cs[2:])) != size-2 || cs[4] != 0x40 {
		return nil, nil, false
	}
	qcd = cs[5:size]
	for _, v := range qcd {
		if v&7 != 0 || v < 8<<3 || v > 16<<3 {
			return nil, nil, false
		}
	}
	cs = cs[size:]
	for len(cs) >= 4 && be.Uint16(cs) == 0xff64 {
		n := 2 + int(be.Uint16(cs[2:]))
		if n < 6 || n > len(cs) {
			return nil, nil, false
		}
		cs = cs[n:]
	}
	// One tile-part, no tile header overrides, exact end of codestream.
	if len(cs) < 16 || string(cs[:6]) != "\xff\x90\x00\x0a\x00\x00" ||
		be.Uint32(cs[6:]) != uint32(len(cs)-2) || string(cs[10:14]) != "\x00\x01\xff\x93" ||
		be.Uint16(cs[len(cs)-2:]) != 0xffd9 {
		return nil, nil, false
	}
	return cs[14 : len(cs)-2], qcd, mct
}
