package jpegxr

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/jpegxrfile"
)

const (
	streamMagic = "WMPHOTO\x00"
	yOnly       = 0
	yuv420      = 1
	yuv422      = 2
	yuv444      = 3
	yuvk        = 4
	outputCMYK  = 4
	outputRGB   = 7
	depth1White = jpegxrfile.Depth1White
	depth1Black = 15
	depth8      = jpegxrfile.Depth8
	depth16     = jpegxrfile.Depth16
	depth16F    = jpegxrfile.Depth16F
	depth32F    = jpegxrfile.Depth32F
)

const maxComponents = 4

type quantValues [maxComponents]int64

type planeHeader struct {
	colorFormat            int
	channels               int
	bands                  int
	scaled                 bool
	chromaX                int
	chromaY                int
	shift                  int
	mantissa, exponentBias int
	uniform                [3]bool
	quant                  [3]quantValues
}

type streamHeader struct {
	planeHeader
	alphaPlane              planeHeader
	width, height           int
	left, top               int
	orientation, depth      int
	outputColor             int
	overlap                 int
	frequency, indexed      bool
	alpha, premultiplied    bool
	trim, hardTiles, legacy bool
	tileX, tileY            []int
	headerBytes             int
}

const maxTilePackets = 1 << 18

func (h streamHeader) packetsPerTile() int {
	if h.frequency {
		return 4 - h.bands
	}
	return 1
}

func (h streamHeader) packetCount() int {
	return (len(h.tileX) - 1) * (len(h.tileY) - 1) * h.packetsPerTile()
}

func readCodestream(src io.Reader) (streamHeader, error) {
	var h streamHeader
	var magic [len(streamMagic)]byte
	if _, err := io.ReadFull(src, magic[:]); err != nil {
		return h, err
	}
	if string(magic[:]) != streamMagic {
		return h, errors.New("invalid JPEG XR codestream signature")
	}
	r := bitReader{src: src}
	revision := r.read(8)
	switch revision {
	case 0x10:
		h.legacy = true
	case 0x11:
	case 0x19:
		h.hardTiles = true
	default:
		return h, fmt.Errorf("%w: codestream revision %#02x", ErrUnsupported, revision)
	}
	tiled := r.bit()
	h.frequency = r.bit()
	h.orientation = int(r.read(3))
	h.indexed = r.bit()
	h.overlap = int(r.read(2))
	if h.overlap == 3 {
		return h, errors.New("invalid JPEG XR overlap mode")
	}
	short := r.bit()
	r.read(1) // arithmetic word-size constraint
	window := r.bit()
	h.trim = r.bit()
	stretched := r.bit()
	r.read(1) // component ordering for packed integer formats
	h.premultiplied = r.bit()
	h.alpha = r.bit()
	h.outputColor = int(r.read(4))
	h.depth = int(r.read(4))
	sizeBits, tileBits := 32, 16
	if short {
		sizeBits, tileBits = 16, 8
	}
	w, height := uint64(r.read(sizeBits))+1, uint64(r.read(sizeBits))+1
	if r.err != nil {
		return h, r.err
	}
	if w > imagelimit.MaxPixels || height > imagelimit.MaxPixels {
		return h, fmt.Errorf("invalid JPEG XR codestream dimensions %dx%d", w, height)
	}
	h.width, h.height = int(w), int(height)
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	nx, ny := 1, 1
	if tiled {
		nx, ny = int(r.read(12))+1, int(r.read(12))+1
	}
	if (h.frequency || nx > 1 || ny > 1) && !h.indexed {
		return h, errors.New("missing JPEG XR tile index")
	}
	h.tileX = readTileBoundaries(&r, nx, tileBits)
	h.tileY = readTileBoundaries(&r, ny, tileBits)
	if stretched {
		return h, fmt.Errorf("%w: tile sample stretching", ErrUnsupported)
	}

	extendedWidth := (h.width + 15) &^ 15
	extendedHeight := (h.height + 15) &^ 15
	if window {
		h.top = int(r.read(6))
		h.left = int(r.read(6))
		bottom, right := int(r.read(6)), int(r.read(6))
		extendedWidth = h.width + h.left + right
		extendedHeight = h.height + h.top + bottom
		if extendedWidth%16 != 0 || extendedHeight%16 != 0 {
			// Older encoders can store the extended size in the size fields.
			if h.width%16 != 0 || h.height%16 != 0 || h.left != 0 || h.top != 0 ||
				right >= h.width || bottom >= h.height {
				return h, errors.New("invalid JPEG XR window margins")
			}
			extendedWidth, extendedHeight = h.width, h.height
			h.width -= right
			h.height -= bottom
		}
	}
	h.tileX[nx], h.tileY[ny] = extendedWidth/16, extendedHeight/16
	for _, boundaries := range [][]int{h.tileX, h.tileY} {
		for i := 1; i < len(boundaries); i++ {
			if boundaries[i] <= boundaries[i-1] {
				return h, errors.New("invalid JPEG XR tile boundaries")
			}
		}
	}
	r.align()
	p, err := readPlaneHeader(&r, h.depth)
	if err != nil {
		return h, err
	}
	h.planeHeader = p
	if h.alpha {
		h.alphaPlane, err = readPlaneHeader(&r, h.depth)
		if err != nil {
			return h, fmt.Errorf("JPEG XR alpha plane: %w", err)
		}
		if h.alphaPlane.colorFormat != yOnly || h.alphaPlane.bands < h.bands {
			return h, errors.New("invalid JPEG XR alpha plane format or bands")
		}
	}
	h.headerBytes = len(streamMagic) + r.pos
	return h, nil
}

// The legacy reserved QP bits are reuse flags in the Microsoft reference.
func readPlaneHeader(r *bitReader, depth int) (planeHeader, error) {
	p := planeHeader{colorFormat: int(r.read(3)), scaled: r.bit(), bands: int(r.read(4))}
	if p.bands > 3 {
		return p, errors.New("invalid JPEG XR subband selection")
	}
	switch p.colorFormat {
	case yOnly:
		p.channels = 1
	case yuvk:
		p.channels = 4
	case yuv420, yuv422, yuv444:
		p.channels = 3
		if p.colorFormat == yuv444 {
			r.read(4)
		} else {
			r.read(1)
			p.chromaX = int(r.read(3))
		}
		if p.colorFormat == yuv420 {
			r.read(1)
			p.chromaY = int(r.read(3))
		} else {
			r.read(4)
		}
		// T.832 allows an unspecified chroma position. Use co-sited samples
		// in that case, as jxrlib does.
		if p.chromaX > 4 {
			p.chromaX = 0
		}
		if p.chromaY > 4 {
			p.chromaY = 0
		}
	default:
		return p, fmt.Errorf("%w: internal color format %d", ErrUnsupported, p.colorFormat)
	}
	switch depth {
	case depth1White, depth1Black, depth8, depth16F:
	case depth32F:
		p.mantissa = int(r.read(8))
		p.exponentBias = int(int8(r.read(8)))
		if p.mantissa > 23 {
			return p, errors.New("invalid JPEG XR float mantissa length")
		}
	case depth16:
		p.shift = int(r.read(8))
		if p.shift > 15 {
			return p, errors.New("invalid JPEG XR integer sample shift")
		}
	default:
		return p, fmt.Errorf("%w: sample depth code %d", ErrUnsupported, depth)
	}
	for band := 0; band < min(3, 4-p.bands); band++ {
		if band > 0 && r.bit() {
			p.uniform[band], p.quant[band] = p.uniform[band-1], p.quant[band-1]
			continue
		}
		p.uniform[band] = r.bit()
		if p.uniform[band] {
			p.quant[band] = readQuantizer(r, p, band)
		}
	}
	r.align()
	return p, r.err
}

func readTileBoundaries(r *bitReader, count, bits int) []int {
	out := make([]int, count+1)
	for i := 1; i < count; i++ {
		out[i] = out[i-1] + int(r.read(bits))
	}
	return out
}

type indexedPacket struct {
	offset int
	number int
}

// readTilePackets returns exact packet slices in tile order, even when the
// stream stores packets by frequency or in another physical order.
func readTilePackets(data []byte, h streamHeader) ([][]byte, error) {
	if h.headerBytes < len(streamMagic) || h.headerBytes > len(data) {
		return nil, io.ErrUnexpectedEOF
	}
	r := bitReader{data: data[h.headerBytes:]}
	packetCount := h.packetCount()
	packetsPerTile := h.packetsPerTile()
	if packetCount < 1 || packetCount > maxTilePackets {
		return nil, errors.New("JPEG XR tile packet count exceeds decoder limits")
	}
	if packetCount > len(r.data) {
		return nil, io.ErrUnexpectedEOF
	}
	order := make([]indexedPacket, 0, packetCount)
	if h.indexed {
		if r.read(16) != 1 {
			return nil, errors.New("invalid JPEG XR tile index signature")
		}
		for i := 0; i < packetCount; i++ {
			offset, escape := r.variableWord()
			if escape == 0xff && h.frequency && packetsPerTile == 4 && i%4 == 3 {
				continue // jxrlib omits empty flexbits packets
			}
			if offset > uint64(len(r.data)) {
				return nil, errors.New("invalid JPEG XR tile packet offset")
			}
			order = append(order, indexedPacket{offset: int(offset), number: i})
		}
	} else {
		order = append(order, indexedPacket{})
	}
	extra, _ := r.variableWord()
	if r.err != nil {
		return nil, r.err
	}
	if extra > uint64(len(r.data)-r.pos) || (extra != 0 && extra < 4) {
		return nil, errors.New("invalid JPEG XR profile section length")
	}
	payload := r.data[r.pos+int(extra):]
	slices.SortFunc(order, func(a, b indexedPacket) int { return a.offset - b.offset })
	out := make([][]byte, packetCount)
	for i, p := range order {
		end := len(payload)
		if i+1 < len(order) {
			end = order[i+1].offset
		}
		if p.offset > len(payload) || end > len(payload) || end-p.offset < 4 {
			return nil, errors.New("invalid or truncated JPEG XR tile packet range")
		}
		out[p.number] = payload[p.offset:end]
	}
	return out, nil
}
