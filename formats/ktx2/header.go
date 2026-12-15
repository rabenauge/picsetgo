package ktx2

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/ktxformat"
	"github.com/rabenauge/picsetgo/internal/pvrtc"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

const (
	ktxHeaderSize  = 80
	levelIndexSize = 24

	supercompressionNone  = 0
	supercompressionBasis = 1
	supercompressionZstd  = 2
	supercompressionZlib  = 3
)

var supercompressionName = [4]string{"none", "BasisLZ", "Zstandard", "ZLIB"}

type pixelFormat struct {
	name, bc string
	bytes    int
	typeSize uint32
	srgb     bool
	bgr      bool
	pvFormat pvrtc.Format
	mobile   texturemobile.Format
}

func (f pixelFormat) hdr() bool { return f.bc == "BC6H_UF16" || f.bc == "BC6H_SF16" }

func vulkanFormat(id uint32) (pixelFormat, bool) {
	f, ok := ktxformat.Vulkan(id)
	return pixelFormat{name: f.Name, bc: f.BC, bytes: f.Bytes, typeSize: f.TypeSize, srgb: f.SRGB, bgr: f.BGR, pvFormat: f.PVFormat, mobile: f.Mobile}, ok
}

func (f pixelFormat) compressed() bool {
	return f.bc != "" || f.pvFormat != 0 || f.mobile != 0
}

// MipLevelInfo describes one mipmap stored in a KTX2 file.
type MipLevelInfo struct {
	Level  int `json:"level"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type mipLevel struct {
	MipLevelInfo
	offset, length int64
}

type textureHeader struct {
	vkFormat, scheme    uint32
	format              pixelFormat
	dfdBytes, kvdBytes  int64
	sgdOffset, sgdBytes int64
	basisGlobal         *etc1sGlobal
	mips                []mipLevel
}

func (h textureHeader) keyValuesEnd() int64 {
	return int64(ktxHeaderSize+len(h.mips)*levelIndexSize) + h.dfdBytes + h.kvdBytes
}

func (h textureHeader) metadataEnd() int64 {
	if h.sgdBytes != 0 {
		return h.sgdOffset + h.sgdBytes
	}
	return h.keyValuesEnd()
}

func readHeader(r io.Reader) (textureHeader, error) {
	var h textureHeader
	if r == nil {
		return h, errors.New("picsetgo: nil reader")
	}
	var head [ktxHeaderSize]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return h, fmt.Errorf("read KTX2 header: %w", err)
	}
	if string(head[:len(Magic)]) != Magic {
		return h, errors.New("invalid KTX2 identifier")
	}
	u32 := func(i int) uint32 { return binary.LittleEndian.Uint32(head[i:]) }
	h.vkFormat, h.scheme = u32(12), u32(44)
	if h.scheme > supercompressionZlib {
		return h, fmt.Errorf("unsupported KTX2 supercompression scheme %d", h.scheme)
	}
	f, ok := vulkanFormat(h.vkFormat)
	if h.vkFormat == 0 {
		// The DFD distinguishes UASTC 4x4 from other undefined formats.
		// BasisLZ levels have variable length and no inflated byte count.
		f = pixelFormat{name: "UNDEFINED", bytes: 16}
	} else if h.scheme == supercompressionBasis {
		return h, errors.New("BasisLZ requires KTX2 VK_FORMAT_UNDEFINED")
	} else if !ok {
		return h, fmt.Errorf("unsupported KTX2 Vulkan format %d", h.vkFormat)
	}
	h.format = f
	if u32(16) != max(1, f.typeSize) {
		return h, fmt.Errorf("invalid KTX2 typeSize %d for %s", u32(16), h.format.name)
	}
	width, height := int(u32(20)), int(u32(24))
	if u32(28) != 0 {
		return h, errors.New("unsupported KTX2 volume texture")
	}
	if u32(32) != 0 {
		return h, errors.New("unsupported KTX2 texture array")
	}
	if u32(36) == 6 {
		return h, errors.New("unsupported KTX2 cubemap")
	}
	if u32(36) != 1 {
		return h, fmt.Errorf("invalid KTX2 face count %d", u32(36))
	}
	if height == 0 {
		return h, errors.New("unsupported KTX2 one-dimensional texture")
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return h, err
	}
	if f.pvFormat != 0 && !f.pvFormat.ValidDimensions(width, height) {
		return h, errors.New("KTX2 PVRTC1 dimensions must be powers of two")
	}
	levelCount := u32(40)
	if levelCount > uint32(bits.Len(uint(max(width, height)))) || (levelCount == 0 && (f.compressed() || h.vkFormat == 0)) {
		return h, fmt.Errorf("invalid KTX2 level count %d for %dx%d %s texture", levelCount, width, height, f.name)
	}
	h.mips = make([]mipLevel, max(levelCount, 1))
	h.dfdBytes, h.kvdBytes = int64(u32(52)), int64(u32(60))
	indexEnd := ktxHeaderSize + len(h.mips)*levelIndexSize
	if h.metadataEnd() > imagelimit.MaxBytes {
		return h, imagelimit.ErrInputTooLarge
	}
	if u32(48) != uint32(indexEnd) || h.dfdBytes < 28 || h.dfdBytes%4 != 0 {
		return h, errors.New("invalid KTX2 data format descriptor range")
	}
	kvdOffset := int64(u32(56))
	if (h.kvdBytes == 0 && kvdOffset != 0) ||
		(h.kvdBytes != 0 && (kvdOffset != int64(indexEnd)+h.dfdBytes || h.kvdBytes%4 != 0)) {
		return h, errors.New("invalid KTX2 key/value data range")
	}
	sgdOffset, sgdBytes := binary.LittleEndian.Uint64(head[64:]), binary.LittleEndian.Uint64(head[72:])
	if h.scheme == supercompressionBasis {
		if sgdBytes > imagelimit.MaxBytes || sgdOffset > imagelimit.MaxBytes-sgdBytes {
			return h, imagelimit.ErrInputTooLarge
		}
		h.sgdOffset, h.sgdBytes = int64(sgdOffset), int64(sgdBytes)
		if h.sgdOffset != (h.keyValuesEnd()+7)&^7 || h.sgdBytes < int64(20+20*len(h.mips)) {
			return h, errors.New("invalid KTX2 BasisLZ supercompression global data range")
		}
	} else if sgdOffset != 0 || sgdBytes != 0 {
		return h, errors.New("unexpected KTX2 supercompression global data")
	}
	var raw [levelIndexSize]byte
	for level := range h.mips {
		if _, err := io.ReadFull(r, raw[:]); err != nil {
			return h, fmt.Errorf("read KTX2 level index: %w", err)
		}
		w, hgt := max(1, width>>level), max(1, height>>level)
		offset := binary.LittleEndian.Uint64(raw[:])
		length := binary.LittleEndian.Uint64(raw[8:])
		inflated := binary.LittleEndian.Uint64(raw[16:])
		if length > imagelimit.MaxBytes || offset > imagelimit.MaxBytes-length {
			return h, imagelimit.ErrInputTooLarge
		}
		columns, rows := w, hgt
		if f.pvFormat != 0 {
			columns, rows = f.pvFormat.WordGrid(w, hgt)
		} else if f.mobile != 0 {
			bw, bh, _ := f.mobile.BlockSize()
			columns, rows = (w+bw-1)/bw, (hgt+bh-1)/bh
		} else if f.bc != "" || h.vkFormat == 0 {
			columns, rows = (w+3)/4, (hgt+3)/4
		}
		expected := uint64(columns) * uint64(rows) * uint64(f.bytes)
		if h.scheme == supercompressionBasis {
			expected = 0
		}
		if length == 0 || inflated != expected || (h.scheme == supercompressionNone && length != expected) {
			return h, fmt.Errorf("invalid KTX2 mipmap %d byte lengths for %dx%d %s", level, w, hgt, f.name)
		}
		h.mips[level] = mipLevel{
			MipLevelInfo: MipLevelInfo{Level: level, Width: w, Height: hgt},
			offset:       int64(offset), length: int64(length),
		}
	}

	// Level index is largest-first, while the corresponding data is
	// smallest-first. Uncompressed levels require lcm(block size, 4) alignment.
	alignment := int64(1)
	if h.scheme == supercompressionNone {
		alignment = int64(max(4, f.bytes))
		if f.bytes == 3 {
			alignment = 12
		}
	}
	end := h.metadataEnd()
	for level := len(h.mips) - 1; level >= 0; level-- {
		mip := h.mips[level]
		if mip.offset != (end+alignment-1)/alignment*alignment {
			return h, fmt.Errorf("invalid KTX2 mipmap %d offset %d", level, mip.offset)
		}
		end = mip.offset + mip.length
	}
	return h, nil
}
