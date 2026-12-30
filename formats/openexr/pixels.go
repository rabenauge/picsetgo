package openexr

import (
	"encoding/binary"
	"errors"
	"math"

	"github.com/mrjoshuak/go-openexr/compression"
	"github.com/mrjoshuak/go-openexr/half"
)

// readPixels consumes validated offsets. Scanlines and level-zero tiles appear
// first in the table, regardless of the physical order of chunks in the file.
func readPixels(data []byte, headerBytes int, h *header, planes map[string][]float32) (int, error) {
	nonfinite := 0
	width, height, _ := windowSize(h.dataWindow)
	chunkWidth, chunkHeight := width, h.compression.ScanlinesPerChunk()
	headerSize := 8
	if h.IsTiled() {
		chunkWidth, chunkHeight = int(h.tiles.XSize), int(h.tiles.YSize)
		headerSize = 20
	}
	var scratch chunkBuffers
	index := 0
	for y := 0; y < height; y += chunkHeight {
		for x := 0; x < width; x += chunkWidth {
			w, ht := min(chunkWidth, width-x), min(chunkHeight, height-y)
			offset := int(binary.LittleEndian.Uint64(data[headerBytes+8*index:]))
			index++
			size := int(binary.LittleEndian.Uint32(data[offset+headerSize-4:]))
			packed := data[offset+headerSize : offset+headerSize+size]
			raw, planar, err := scratch.unpackChunk(packed, h, w, ht, int(h.dataWindow.Min.X)+x, int(h.dataWindow.Min.Y)+y)
			if err != nil {
				return 0, err
			}
			rowBytes := 0
			for _, ch := range h.channels {
				rowBytes += w * ch.Type.Size()
			}
			channelOffset := 0
			for _, ch := range h.channels {
				stride := ch.Type.Size()
				if dst := planes[ch.Name]; dst != nil {
					for row := 0; row < ht; row++ {
						src := row*rowBytes + channelOffset
						if planar {
							src = channelOffset*ht + row*w*stride
						}
						out := dst[(y+row)*width+x:][:w]
						samples := raw[src:][:w*stride]
						if ch.Type == pixelHalf {
							for col := range out {
								bits := binary.LittleEndian.Uint16(samples[2*col:])
								out[col] = half.FromBits(bits).Float32()
								if bits&0x7c00 == 0x7c00 {
									nonfinite++
								}
							}
						} else {
							for col := range out {
								bits := binary.LittleEndian.Uint32(samples[4*col:])
								out[col] = math.Float32frombits(bits)
								if bits&0x7f800000 == 0x7f800000 {
									nonfinite++
								}
							}
						}
					}
				}
				channelOffset += w * stride
			}
		}
	}
	return nonfinite, nil
}

// Reuse both workspaces within a single file. Short edge tiles and the
// last scanline block only see the prefix belonging to that chunk.
type chunkBuffers struct {
	predicted, raw []byte
}

// All codecs except PIZ return row/channel/pixel order. PIZ returns channel
// planes; use those directly to avoid a second full-chunk allocation.
func (b *chunkBuffers) unpackChunk(src []byte, h *header, w, ht, minX, minY int) (raw []byte, planar bool, err error) {
	expected := 0
	for _, ch := range h.channels {
		expected += w * ht * ch.Type.Size()
	}
	// OpenEXR stores canonical uncompressed bytes when compression saves no space.
	if len(src) == expected {
		return src, false, nil
	}
	switch h.compression {
	case compressionRLE, compressionZIP, compressionZIPS:
		if len(src) == 0 {
			return nil, false, errors.New("empty OpenEXR chunk")
		}
		if cap(b.predicted) < expected {
			b.predicted = make([]byte, expected)
			b.raw = make([]byte, expected)
		}
		predicted := b.predicted[:expected]
		if h.compression == compressionRLE {
			err = compression.RLEDecompressTo(src, predicted)
		} else {
			err = compression.ZIPDecompressTo(predicted, src)
		}
		if err != nil {
			return nil, false, err
		}
		// Reverse the OpenEXR byte predictor and even/odd separation.
		raw = b.raw[:expected]
		// HALF, FLOAT and UINT channels all have even-sized samples.
		half := expected / 2
		last := byte(128)
		for i, delta := range predicted[:half] {
			last += delta - 128
			raw[2*i] = last
		}
		for i, delta := range predicted[half:] {
			last += delta - 128
			raw[2*i+1] = last
		}
	case compressionPIZ:
		channels := make([]compression.PIZChannel, len(h.channels))
		for i, ch := range h.channels {
			channels[i] = compression.PIZChannel{Size: ch.Type.Size() / 2, NX: w, NY: ht}
		}
		raw, err = compression.PIZDecompressBytesChannels(src, channels)
		planar = true
	case compressionPXR24:
		channels := make([]compression.ChannelInfo, len(h.channels))
		for i, ch := range h.channels {
			channels[i] = compression.ChannelInfo{Type: int(ch.Type), Width: w, Height: ht, YSampling: 1, FirstY: minY}
		}
		raw, err = compression.PXR24Decompress(src, channels, w, ht, expected)
	case compressionB44, compressionB44A:
		channels := make([]compression.B44ChannelInfo, len(h.channels))
		for i, ch := range h.channels {
			channels[i] = compression.B44ChannelInfo{Type: int(ch.Type), Width: w, Height: ht, IsLinear: ch.PLinear, XSampling: 1, YSampling: 1}
		}
		raw, err = compression.B44Decompress(src, channels, w, ht, expected)
	case compressionDWAA, compressionDWAB:
		channels := make([]compression.DwaChannel, len(h.channels))
		for i, ch := range h.channels {
			channels[i] = compression.DwaChannel{Name: ch.Name, PixelType: int(ch.Type), PLinear: ch.PLinear, XSampling: 1, YSampling: 1}
		}
		raw = make([]byte, expected)
		err = compression.DWADecompress(src, channels, minX, minX+w-1, minY, minY+ht-1, raw)
	default:
		return nil, false, errors.New("invalid OpenEXR compression")
	}
	if err != nil {
		return nil, false, err
	}
	if len(raw) != expected {
		return nil, false, errors.New("invalid OpenEXR decompressed chunk size")
	}
	return raw, planar, nil
}
