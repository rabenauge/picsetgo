package ktx

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/bits"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

const (
	magic1           = "\xabKTX 11\xbb\r\n\x1a\n"
	magic2           = "\xabKTX 20\xbb\r\n\x1a\n"
	headerSize1      = 64
	headerSize2      = 80
	levelIndexSize   = 24
	maxMetadataBytes = 16 << 20
	maxKeys          = 16384
)

var little = binary.LittleEndian

type span struct{ offset, length uint64 }

func (s span) end() uint64 { return s.offset + s.length }

type document struct {
	version       Version
	order         binary.ByteOrder
	width, height int
	texture       metadata.TextureMetadata
	prefix        []byte // Includes the KTX2 level index and DFD.
	dfdStart      int
	keyBytes      int
	keys          []keyValue
	sgd           span
	levels        []span // KTX2 level index order (largest first).
	alignment     int
	scheme        uint32
	rgbaChannels  uint8
	storedLevels  int
}

func (d *document) shape(width, height, depth, layers, faces, mipmaps uint32, paletted bool) error {
	if width == 0 || width > math.MaxInt32 || height > math.MaxInt32 || (height == 0 && depth != 0) {
		return fmt.Errorf("invalid KTX texture dimensions %dx%dx%d", width, height, depth)
	}
	if faces != 1 && (faces != 6 || depth != 0 || height != width) {
		return fmt.Errorf("invalid KTX face count or cubemap dimensions")
	}
	if mipmaps > uint32(bits.Len32(max(width, height, depth))) {
		return fmt.Errorf("invalid KTX mipmap count %d", mipmaps)
	}
	d.width, d.height = int(width), int(height)
	d.texture.Depth, d.texture.ArraySize, d.texture.FaceCount = depth, layers, faces
	d.texture.MipmapCount, d.texture.GenerateMipmaps = max(1, mipmaps), mipmaps == 0
	d.texture.MipmapLevels = textureinfo.Levels(width, height, depth, d.texture.MipmapCount)
	d.storedLevels = int(d.texture.MipmapCount)
	if paletted {
		d.storedLevels = 1 // The OES palette and all levels are stored as one block.
	}
	switch {
	case faces == 6:
		d.texture.Type = "cubemap"
	case depth != 0:
		d.texture.Type = "3D"
	case height != 0:
		d.texture.Type = "2D"
	default:
		d.texture.Type = "1D"
	}
	return nil
}

func (d *document) readHeader1(r io.Reader) error {
	h := make([]byte, headerSize1)
	if _, err := io.ReadFull(r, h); err != nil {
		return err
	}
	if string(h[:12]) != magic1 {
		return fmt.Errorf("invalid KTX1 identifier")
	}
	switch little.Uint32(h[12:]) {
	case 0x04030201:
		d.order, d.texture.ByteOrder = little, "little"
	case 0x01020304:
		d.order, d.texture.ByteOrder = binary.BigEndian, "big"
	default:
		return fmt.Errorf("invalid KTX1 endianness marker")
	}
	u := func(at int) uint32 { return d.order.Uint32(h[at:]) }
	t := &d.texture
	t.GLType, t.TypeSize, t.GLFormat = u(16), u(20), u(24)
	t.GLInternalFormat, t.GLBaseInternalFormat = u(28), u(32)
	if !validTypeSize(t.TypeSize) || (t.GLType == 0) != (t.GLFormat == 0) ||
		(t.GLType == 0 && t.TypeSize != 1) || t.GLInternalFormat == 0 || t.GLBaseInternalFormat == 0 {
		return fmt.Errorf("invalid KTX1 GL format fields")
	}
	paletted := t.GLInternalFormat >= 0x8b90 && t.GLInternalFormat <= 0x8b99
	if err := d.shape(u(36), u(40), u(44), u(48), u(52), u(56), paletted); err != nil {
		return err
	}
	if paletted && d.texture.FaceCount != 1 {
		return fmt.Errorf("invalid KTX1 paletted cubemap")
	}
	if u(60) > maxMetadataBytes {
		return fmt.Errorf("%w: KTX1 key/value section exceeds byte limit", metadata.ErrUnsupported)
	}
	d.prefix, d.keyBytes = h, int(u(60))
	return nil
}

func validTypeSize(n uint32) bool { return n == 1 || n == 2 || n == 4 || n == 8 }

func (d *document) readHeader2(r io.Reader) error {
	h := make([]byte, headerSize2)
	if _, err := io.ReadFull(r, h); err != nil {
		return err
	}
	if string(h[:12]) != magic2 {
		return fmt.Errorf("invalid KTX2 identifier")
	}
	u := func(at int) uint32 { return little.Uint32(h[at:]) }
	d.order, d.texture.ByteOrder = little, "little"
	vk, scheme := u(12), u(44)
	d.scheme = scheme
	d.texture.VKFormat, d.texture.SupercompressionScheme, d.texture.TypeSize = &vk, &scheme, u(16)
	if !validTypeSize(d.texture.TypeSize) || (vk == 0 && d.texture.TypeSize != 1) || (scheme == 1 && vk != 0) {
		return fmt.Errorf("invalid KTX2 type size or BasisLZ format")
	}
	if err := d.shape(u(20), u(24), u(28), u(32), u(36), u(40), false); err != nil {
		return err
	}

	d.dfdStart = headerSize2 + levelIndexSize*d.storedLevels
	dfdBytes, kvBytes := u(52), u(60)
	if dfdBytes > maxMetadataBytes || kvBytes > maxMetadataBytes-dfdBytes {
		return fmt.Errorf("%w: KTX2 metadata exceeds byte limit", metadata.ErrUnsupported)
	}
	dfdEnd := d.dfdStart + int(dfdBytes)
	if u(48) != uint32(d.dfdStart) || dfdBytes < 28 || dfdBytes%4 != 0 ||
		(kvBytes == 0 && u(56) != 0) || (kvBytes != 0 && u(56) != uint32(dfdEnd)) {
		return fmt.Errorf("invalid KTX2 DFD or key/value range")
	}
	d.keyBytes = int(kvBytes)
	d.prefix = append(h, make([]byte, dfdEnd-headerSize2)...)
	if _, err := io.ReadFull(r, d.prefix[headerSize2:]); err != nil {
		return err
	}
	if err := d.descriptor(d.prefix[d.dfdStart:]); err != nil {
		return err
	}
	if err := d.index(h); err != nil {
		return err
	}
	return nil
}

func (d *document) descriptor(b []byte) error {
	if little.Uint32(b) != uint32(len(b)) {
		return fmt.Errorf("invalid KTX2 descriptor total size")
	}
	for pos := 4; pos < len(b); {
		if len(b)-pos < 8 {
			return fmt.Errorf("truncated KTX2 descriptor block")
		}
		n := int(little.Uint16(b[pos+6:]))
		if n < 8 || n%4 != 0 || n > len(b)-pos {
			return fmt.Errorf("invalid KTX2 descriptor block size")
		}
		if pos == 4 && (little.Uint32(b[pos:]) != 0 || n < 24 || (n-24)%16 != 0) {
			return fmt.Errorf("invalid KTX2 basic descriptor")
		}
		pos += n
	}
	t := &d.texture
	t.BlockWidth, t.BlockHeight, t.BlockDepth = uint16(b[16])+1, uint16(b[17])+1, uint16(b[18])+1
	if zero(b[21:28]) {
		t.BytesPerBlock = uint16(b[20])
	}
	if b[12] == 1 { // KHR_DF_MODEL_RGBSDA
		end := 4 + int(little.Uint16(b[10:]))
		for pos := 28; pos < end; pos += 16 {
			channel := b[pos+3] & 15
			if channel <= 2 {
				d.rgbaChannels |= 1 << channel
			} else if channel == 15 {
				d.rgbaChannels |= 1 << 3
			}
		}
	}
	d.alignment = 1
	if d.scheme != 0 {
		return nil
	}
	block := int(t.BytesPerBlock)
	switch *t.VKFormat {
	case 128: // VK_FORMAT_D16_UNORM_S8_UINT
		block = 4
	case 130: // VK_FORMAT_D32_SFLOAT_S8_UINT
		block = 8
	}
	if block == 0 {
		// Header inspection still works. Rewriting needs a known alignment.
		d.alignment = 0
	} else {
		switch block % 4 {
		case 0:
			d.alignment = block
		case 2:
			d.alignment = block * 2
		default:
			d.alignment = block * 4
		}
	}
	return nil
}

func (d *document) index(h []byte) error {
	end := uint64(len(d.prefix) + d.keyBytes)
	sgdOff, sgdLen := little.Uint64(h[64:]), little.Uint64(h[72:])
	if sgdLen == 0 {
		if sgdOff != 0 || d.scheme == 1 {
			return fmt.Errorf("invalid KTX2 global data range")
		}
	} else {
		if d.scheme == 0 || d.scheme == 2 || d.scheme == 3 || sgdOff != uint64(align(int(end), 8)) ||
			sgdLen > math.MaxUint64-sgdOff || (d.scheme == 1 && sgdLen < 20) {
			return fmt.Errorf("invalid KTX2 global data range")
		}
		d.sgd = span{sgdOff, sgdLen}
		end = d.sgd.end()
	}
	d.levels = make([]span, d.storedLevels)
	for i := len(d.levels) - 1; i >= 0; i-- {
		entry := d.prefix[headerSize2+levelIndexSize*i:]
		off, n, inflated := little.Uint64(entry), little.Uint64(entry[8:]), little.Uint64(entry[16:])
		if n == 0 || n > math.MaxUint64-off ||
			(d.scheme == 0 && inflated != n) || (d.scheme == 1 && inflated != 0) ||
			((d.scheme == 2 || d.scheme == 3) && inflated == 0) {
			return fmt.Errorf("invalid KTX2 mipmap %d byte range or length", i)
		}
		if off < end || (d.alignment != 0 && d.scheme <= 3 && off-end != padding(end, uint64(d.alignment))) {
			return fmt.Errorf("invalid KTX2 mipmap %d offset %d", i, off)
		}
		d.levels[i] = span{off, n}
		end = d.levels[i].end()
	}
	return nil
}

func (d *document) validatePayload(data []byte) error {
	pos := len(d.prefix) + d.keyBytes
	if d.version == Version1 {
		faces := 1
		if d.texture.FaceCount == 6 && d.texture.ArraySize == 0 {
			faces = 6 // Non-array cubemaps use per-face sizes.
		}
		for level := range d.storedLevels {
			if len(data)-pos < 4 {
				return fmt.Errorf("truncated KTX1 mipmap %d size", level)
			}
			n := d.order.Uint32(data[pos:])
			pos += 4
			if n == 0 || n > uint32(len(data)-pos) {
				return fmt.Errorf("invalid KTX1 mipmap %d image size", level)
			}
			for range faces {
				padded := align(int(n), 4)
				if padded > len(data)-pos || !zero(data[pos+int(n):pos+padded]) {
					return fmt.Errorf("truncated KTX1 mipmap %d or invalid padding", level)
				}
				pos += padded
			}
		}
		return nil
	}
	if d.levels[0].end() > uint64(len(data)) {
		return fmt.Errorf("truncated KTX2 mipmap data")
	}
	start := uint64(pos)
	if d.sgd.length != 0 {
		if !zero(data[start:d.sgd.offset]) {
			return fmt.Errorf("invalid KTX2 global data padding")
		}
		start = d.sgd.end()
	}
	for i := len(d.levels) - 1; i >= 0; i-- {
		level := d.levels[i]
		if d.scheme <= 3 && !zero(data[start:level.offset]) {
			return fmt.Errorf("invalid KTX2 mipmap %d padding", i)
		}
		start = level.end()
	}
	return nil
}

func align(n, alignment int) int { return (n + alignment - 1) / alignment * alignment }

func padding(position, alignment uint64) uint64 {
	return (alignment - position%alignment) % alignment
}

func zero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

func readDocument(ctx context.Context, src io.Reader, version Version) (*document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, fmt.Errorf("KTX: missing input stream")
	}
	d := &document{version: version}
	r := streamio.WithContext(ctx, src)
	var err error
	switch version {
	case Version1:
		err = d.readHeader1(r)
	case Version2:
		err = d.readHeader2(r)
	default:
		return nil, fmt.Errorf("%w: KTX version %d", metadata.ErrUnsupported, version)
	}
	if err != nil {
		return nil, fmt.Errorf("read KTX%d header: %w", version, err)
	}
	b := make([]byte, d.keyBytes)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, fmt.Errorf("read KTX%d key/value section: %w", version, err)
	}
	d.keys, err = parseKeys(ctx, b, d.order, version == Version2)
	return d, err
}

func validateSource(ctx context.Context, src io.Reader, version Version) ([]byte, *document, error) {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, nil, err
	}
	d, err := readDocument(ctx, bytes.NewReader(data), version)
	if err != nil {
		return nil, nil, err
	}
	if err := d.validatePayload(data); err != nil {
		return nil, nil, err
	}
	return data, d, ctx.Err()
}
