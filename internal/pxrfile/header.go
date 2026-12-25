// Package pxrfile parses the fixed Pixar picture header shared by the
// image decoder and the metadata reader.
package pxrfile

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const Magic = "\x80\xe8\x00\x00"
const HeaderSize = 512

type Header struct {
	Version    int    `json:"version"`
	Label      string `json:"label,omitempty"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	TileWidth  int    `json:"tileWidth"`
	TileHeight int    `json:"tileHeight"`
	Mask       int    `json:"channelMask"`
	Storage    int    `json:"storage"`
	BlockSize  int    `json:"blockSize"`
	AlphaMode  int    `json:"alphaMode"`
	XOffset    int    `json:"xOffset"`
	YOffset    int    `json:"yOffset"`
}

func (h Header) Channels() int { return bits.OnesCount(uint(h.Mask)) }

func (h Header) Depth() int {
	if h.Storage&1 != 0 {
		return 12
	}
	return 8
}

func (h Header) HasAlpha() bool { return h.Mask&1 != 0 && h.Mask != 1 }

func (h Header) Compression() string {
	if h.Storage < 2 {
		return "RLE"
	}
	return "None"
}

func Parse(b []byte) (Header, error) {
	if len(b) < HeaderSize {
		return Header{}, io.ErrUnexpectedEOF
	}
	if string(b[:4]) != Magic {
		return Header{}, errors.New("pxr: invalid signature")
	}
	u := func(i int) int { return int(binary.LittleEndian.Uint16(b[i:])) }
	label, _, _ := bytes.Cut(b[6:252], []byte{0})
	h := Header{
		Version: u(4), Label: strings.ToValidUTF8(strings.TrimSpace(string(label)), "�"),
		Width: u(418), Height: u(416), TileWidth: u(422), TileHeight: u(420),
		Mask: u(424), Storage: u(426), BlockSize: u(428), AlphaMode: u(430),
		XOffset: int(int16(u(432))), YOffset: int(int16(u(434))),
	}
	if err := imagelimit.Dimensions(h.Width, h.Height); err != nil {
		return Header{}, err
	}
	if h.Mask == 0 || h.Mask > 15 || h.Storage > 3 || h.HasAlpha() && h.AlphaMode > 1 {
		return Header{}, fmt.Errorf("pxr: invalid channels %#x, storage %d or alpha mode %d", h.Mask, h.Storage, h.AlphaMode)
	}
	// Some simple dumped files omit the tile dimensions and directory.
	if h.TileWidth == 0 && h.TileHeight == 0 && h.Storage >= 2 {
		h.TileWidth, h.TileHeight = h.Width, h.Height
	}
	if h.TileWidth == 0 || h.TileWidth > h.Width || h.TileHeight == 0 || h.TileHeight > h.Height {
		return Header{}, errors.New("pxr: invalid tile dimensions")
	}
	if h.Storage < 2 && h.BlockSize == 1 {
		return Header{}, errors.New("pxr: invalid block size")
	}
	return h, nil
}
