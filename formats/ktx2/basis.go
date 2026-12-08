package ktx2

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/basiscodec"
)

const (
	modelETC1S = 163
	modelUASTC = 166 // LDR, 4x4 blocks
)

// basisChannels describes how to recover the logical components from the
// transcoder's RGBA output. Both ETC1S and UASTC can store green in alpha.
type basisChannels uint8

const (
	basisRGB basisChannels = iota
	basisRGBA
	basisRed
	basisRG
	basisRGFromAlpha
)

func readBasisChannels(r io.Reader, scheme uint32, basic [16]byte, size int64) (basisChannels, error) {
	if basic[0] != modelETC1S && basic[0] != modelUASTC {
		return 0, fmt.Errorf("unsupported KTX2 VK_FORMAT_UNDEFINED color model %d", basic[0])
	}
	etc1s := basic[0] == modelETC1S
	if etc1s != (scheme == supercompressionBasis) {
		return 0, errors.New("Basis color model disagrees with supercompression scheme")
	}
	if [4]byte(basic[4:8]) != [4]byte{3, 3, 0, 0} {
		return 0, errors.New("invalid Basis texel block dimensions")
	}
	if size != 16 && !(etc1s && size == 32) {
		return 0, errors.New("invalid Basis sample count")
	}
	var ids [2]byte
	blockBytes := byte(16)
	if etc1s {
		blockBytes = 8
	}
	secondPlane := byte(0)
	if size == 32 {
		secondPlane = 8
	}
	// Older KTX writers used zero for the plane size after compression.
	planeValid := func(value, expected byte) bool {
		return value == expected || (scheme != supercompressionNone && value == 0)
	}
	if !planeValid(basic[8], blockBytes) || !planeValid(basic[9], secondPlane) ||
		[6]byte(basic[10:]) != [6]byte{} {
		return 0, errors.New("invalid Basis texel block plane sizes")
	}
	for i := range int(size / 16) {
		var sample [16]byte
		if _, err := io.ReadFull(r, sample[:]); err != nil {
			return 0, err
		}
		if binary.LittleEndian.Uint16(sample[:]) != uint16(64*i) || sample[2] != 8*blockBytes-1 {
			return 0, errors.New("invalid Basis sample bit range")
		}
		ids[i] = sample[3] & 15
	}
	if etc1s {
		switch {
		case size == 16 && ids[0] == 0:
			return basisRGB, nil
		case size == 16 && ids[0] == 3:
			return basisRed, nil
		case ids == [2]byte{0, 15}:
			return basisRGBA, nil
		case ids == [2]byte{3, 4}:
			return basisRGFromAlpha, nil
		}
	} else {
		switch ids[0] {
		case 0:
			return basisRGB, nil
		case 3:
			return basisRGBA, nil
		case 4:
			return basisRed, nil
		case 5:
			return basisRGFromAlpha, nil
		case 6:
			return basisRG, nil
		}
	}
	return 0, fmt.Errorf("invalid Basis channel IDs %v for color model %d", ids[:size/16], basic[0])
}

type etc1sGlobal struct {
	endpointCount, selectorCount int
	endpoints, selectors, tables []byte
	levels                       []etc1sSlices
}

type etc1sSlices struct {
	rgbOffset, rgbLength, alphaOffset, alphaLength int
}

func (h *textureHeader) readBasisGlobal(r io.Reader, channels basisChannels) error {
	if _, err := io.CopyN(io.Discard, r, h.sgdOffset-h.keyValuesEnd()); err != nil {
		return err
	}
	var header [20]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	g := &etc1sGlobal{
		endpointCount: int(binary.LittleEndian.Uint16(header[:])),
		selectorCount: int(binary.LittleEndian.Uint16(header[2:])),
		levels:        make([]etc1sSlices, len(h.mips)),
	}
	endpoints := int64(binary.LittleEndian.Uint32(header[4:]))
	selectors := int64(binary.LittleEndian.Uint32(header[8:]))
	tables := int64(binary.LittleEndian.Uint32(header[12:]))
	if g.endpointCount == 0 || g.selectorCount == 0 || endpoints == 0 || selectors == 0 || tables == 0 ||
		binary.LittleEndian.Uint32(header[16:]) != 0 ||
		h.sgdBytes != int64(20+20*len(h.mips))+endpoints+selectors+tables {
		return errors.New("invalid codebook lengths or counts")
	}
	hasAlpha := channels == basisRGBA || channels == basisRGFromAlpha
	for i, mip := range h.mips {
		var desc [20]byte
		if _, err := io.ReadFull(r, desc[:]); err != nil {
			return err
		}
		if binary.LittleEndian.Uint32(desc[:]) != 0 {
			return errors.New("unsupported BasisLZ image flags for a still texture")
		}
		rgb := int64(binary.LittleEndian.Uint32(desc[4:]))
		rgbLen := int64(binary.LittleEndian.Uint32(desc[8:]))
		alpha := int64(binary.LittleEndian.Uint32(desc[12:]))
		alphaLen := int64(binary.LittleEndian.Uint32(desc[16:]))
		if rgbLen == 0 || rgb+rgbLen > mip.length || alpha+alphaLen > mip.length ||
			hasAlpha != (alphaLen != 0) || (alphaLen == 0 && alpha != 0) ||
			(alphaLen != 0 && rgb < alpha+alphaLen && alpha < rgb+rgbLen) {
			return fmt.Errorf("invalid ETC1S slice ranges at mipmap %d", i)
		}
		g.levels[i] = etc1sSlices{int(rgb), int(rgbLen), int(alpha), int(alphaLen)}
	}
	data, err := readBasisData(r, endpoints+selectors+tables)
	if err != nil {
		return err
	}
	g.endpoints, g.selectors, g.tables = data[:endpoints], data[endpoints:endpoints+selectors], data[endpoints+selectors:]
	h.basisGlobal = g
	return nil
}

// Grow with the input so truncated streams need not allocate an entire level
// or codebook on the strength of the header alone.
func readBasisData(r io.Reader, size int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, size))
	if err == nil && int64(len(data)) != size {
		err = io.ErrUnexpectedEOF
	}
	return data, err
}

func (h textureHeader) decodeBasis(r io.Reader, mip mipLevel, display displayMetadata) (*image.NRGBA, error) {
	w, height := mip.Width, mip.Height
	var img *image.NRGBA
	if g := h.basisGlobal; g != nil {
		data, err := readBasisData(r, mip.length)
		if err != nil {
			return nil, err
		}
		s := g.levels[mip.Level]
		rgb := data[s.rgbOffset : s.rgbOffset+s.rgbLength]
		alpha := data[s.alphaOffset : s.alphaOffset+s.alphaLength]
		img, err = basiscodec.DecodeETC1S(w, height, g.endpointCount, g.selectorCount, g.endpoints, g.selectors, g.tables, rgb, alpha)
		if err != nil {
			return nil, err
		}
	} else {
		columns, rows := (w+3)/4, (height+3)/4
		err := readUnitChunks(r, columns*rows, 16, func(index int, data []byte) error {
			if img == nil {
				img = image.NewNRGBA(image.Rect(0, 0, w, height))
			}
			for len(data) > 0 {
				x, y := 4*(index%columns), 4*(index/columns)
				if err := basiscodec.WriteUASTCBlock(img, x, y, data[:16]); err != nil {
					return fmt.Errorf("UASTC block (%d,%d): %w", x/4, y/4, err)
				}
				index++
				data = data[16:]
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	// Expand to logical RGBA before KTXswizzle or alpha conversion.
	if display.basisChannels != basisRGBA {
		for i := 0; i < len(img.Pix); i += 4 {
			p := img.Pix[i : i+4]
			switch display.basisChannels {
			case basisRed:
				p[1], p[2] = 0, 0
			case basisRG:
				p[2] = 0
			case basisRGFromAlpha:
				p[1], p[2] = p[3], 0
			}
			p[3] = 255
		}
	}
	display.applyNRGBA(img)
	return img, nil
}
