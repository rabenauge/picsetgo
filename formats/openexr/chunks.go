package openexr

import (
	"encoding/binary"
	"errors"
)

// Validate the complete offset table and chunk layout before allocating pixels.
func validateChunks(data []byte, headerBytes int, h *header) error {
	count := h.ChunksInFile()
	if count <= 0 || count > (len(data)-headerBytes)/8 {
		return errors.New("invalid or truncated OpenEXR offset table")
	}
	tableEnd := headerBytes + 8*count
	bytesPerPixel := 0
	for i := 0; i < h.Channels().Len(); i++ {
		bytesPerPixel += h.Channels().At(i).Type.Size()
	}
	index := 0
	check := func(coords []int32, width, height int) error {
		offset := binary.LittleEndian.Uint64(data[headerBytes+8*index:])
		index++
		headerSize := 4*len(coords) + 4
		if offset < uint64(tableEnd) || offset > uint64(len(data)) || uint64(len(data))-offset < uint64(headerSize) {
			return errors.New("invalid OpenEXR chunk offset")
		}
		start := int(offset)
		for i, want := range coords {
			if int32(binary.LittleEndian.Uint32(data[start+4*i:])) != want {
				return errors.New("invalid OpenEXR chunk coordinates")
			}
		}
		size := uint64(binary.LittleEndian.Uint32(data[start+headerSize-4:]))
		rawSize := uint64(width) * uint64(height) * uint64(bytesPerPixel)
		if size == 0 || size > uint64(len(data))-offset-uint64(headerSize) {
			return errors.New("empty or truncated OpenEXR pixel chunk")
		}
		if size > rawSize || (h.Compression() == compressionNone && size != rawSize) {
			return errors.New("invalid OpenEXR pixel chunk size")
		}
		if h.Compression() == compressionPIZ && size < rawSize {
			if err := validatePIZ(data[start+headerSize : start+headerSize+int(size)]); err != nil {
				return err
			}
		}
		return nil
	}
	if !h.IsTiled() {
		dw := h.DataWindow()
		width, _, _ := windowSize(dw)
		step := h.Compression().ScanlinesPerChunk()
		for y := int(dw.Min.Y); y <= int(dw.Max.Y); {
			lines := min(step, int(dw.Max.Y)-y+1)
			if err := check([]int32{int32(y)}, width, lines); err != nil {
				return err
			}
			y += lines
		}
	} else {
		td := h.TileDescription()
		for ly := 0; ly < h.NumYLevels(); ly++ {
			for lx := 0; lx < h.NumXLevels(); lx++ {
				if td.Mode == levelMipmap && lx != ly {
					continue
				}
				for y := 0; y < h.NumYTiles(ly); y++ {
					for x := 0; x < h.NumXTiles(lx); x++ {
						w := min(int(td.XSize), h.LevelWidth(lx)-x*int(td.XSize))
						hgt := min(int(td.YSize), h.LevelHeight(ly)-y*int(td.YSize))
						if err := check([]int32{int32(x), int32(y), int32(lx), int32(ly)}, w, hgt); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	return nil
}

// Upstream converts the Huffman block's uint32 size to int before checking it.
// Validate in unsigned arithmetic first, including on 32-bit/WASM targets.
func validatePIZ(data []byte) error {
	if len(data) < 8 {
		return errors.New("truncated OpenEXR PIZ header")
	}
	lo, hi := int(binary.LittleEndian.Uint16(data)), int(binary.LittleEndian.Uint16(data[2:]))
	pos := 4
	if lo <= hi && hi < 8192 {
		pos += hi - lo + 1
	} else if lo != 8192 || hi != 0 {
		return errors.New("invalid OpenEXR PIZ bitmap range")
	}
	if pos > len(data)-4 {
		return errors.New("truncated OpenEXR PIZ bitmap")
	}
	n := uint64(binary.LittleEndian.Uint32(data[pos:]))
	if n > uint64(len(data)-pos-4) {
		return errors.New("invalid OpenEXR PIZ Huffman size")
	}
	if n < 20 {
		return errors.New("truncated OpenEXR PIZ Huffman header")
	}
	huff := data[pos+4 : pos+4+int(n)]
	tableBytes := uint64(binary.LittleEndian.Uint32(huff[8:]))
	bits := uint64(binary.LittleEndian.Uint32(huff[12:]))
	// The upstream fast decoder accepts an empty bitstream without filling
	// its pooled output. Every nonempty pixel chunk needs actual coded bits.
	if bits == 0 || tableBytes+(bits+7)/8 > n-20 {
		return errors.New("empty or truncated OpenEXR PIZ Huffman stream")
	}
	return nil
}
