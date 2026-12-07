package openexr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
)

// Container parsing follows https://openexr.com/en/latest/OpenEXRFileLayout.html.
// Only compression and HALF conversion come from go-openexr; its filesystem
// package is deliberately not imported so the decoder also works in browsers.
type point struct{ X, Y int32 }
type box2i struct{ Min, Max point }
type pixelType uint32

const (
	pixelUint pixelType = iota
	pixelHalf
	pixelFloat
)

func (p pixelType) Size() int {
	switch p {
	case pixelHalf:
		return 2
	case pixelUint, pixelFloat:
		return 4
	}
	return 0
}
func (p pixelType) String() string {
	switch p {
	case pixelUint:
		return "uint"
	case pixelHalf:
		return "half"
	case pixelFloat:
		return "float"
	}
	return "unknown"
}

type compressionType byte

const (
	compressionNone compressionType = iota
	compressionRLE
	compressionZIPS
	compressionZIP
	compressionPIZ
	compressionPXR24
	compressionB44
	compressionB44A
	compressionDWAA
	compressionDWAB
)

func (c compressionType) ScanlinesPerChunk() int {
	return [...]int{1, 1, 1, 16, 32, 16, 32, 32, 32, 256}[c]
}
func (c compressionType) String() string {
	return [...]string{"none", "rle", "zips", "zip", "piz", "pxr24", "b44", "b44a", "dwaa", "dwab"}[c]
}

const (
	levelOne = iota
	levelMipmap
	levelRipmap
)
const roundUp = 1
const lineOrderRandom = 2
const attrString = "string"

type tileDescription struct {
	XSize, YSize       uint32
	Mode, RoundingMode byte
}
type channel struct {
	Name                 string
	Type                 pixelType
	PLinear              bool
	XSampling, YSampling int32
}
type channelList []channel

func (c channelList) Len() int         { return len(c) }
func (c channelList) At(i int) channel { return c[i] }

type attribute struct {
	Type  string
	Value []byte
}
type header struct {
	attrs                     map[string]attribute
	channels                  channelList
	dataWindow, displayWindow box2i
	compression               compressionType
	lineOrder                 byte
	tiles                     *tileDescription
}

func (h *header) DataWindow() box2i                 { return h.dataWindow }
func (h *header) DisplayWindow() box2i              { return h.displayWindow }
func (h *header) Channels() channelList             { return h.channels }
func (h *header) Compression() compressionType      { return h.compression }
func (h *header) LineOrder() byte                   { return h.lineOrder }
func (h *header) IsTiled() bool                     { return h.tiles != nil }
func (h *header) TileDescription() *tileDescription { return h.tiles }
func (h *header) Has(name string) bool              { _, ok := h.attrs[name]; return ok }
func (h *header) Get(name string) *attribute {
	v, ok := h.attrs[name]
	if !ok {
		return nil
	}
	return &v
}
func (h *header) levels(size int) int {
	if h.tiles == nil || h.tiles.Mode == levelOne {
		return 1
	}
	n := 1
	for size > 1 {
		size = (size + int(h.tiles.RoundingMode)) / 2
		n++
	}
	return n
}
func (h *header) NumXLevels() int {
	w, ht, _ := windowSize(h.dataWindow)
	if h.tiles.Mode == levelMipmap {
		w = max(w, ht)
	}
	return h.levels(w)
}
func (h *header) NumYLevels() int {
	w, ht, _ := windowSize(h.dataWindow)
	if h.tiles.Mode == levelMipmap {
		ht = max(w, ht)
	}
	return h.levels(ht)
}
func (h *header) levelSize(size, level int) int {
	for i := 0; i < level && size > 1; i++ {
		size = (size + int(h.tiles.RoundingMode)) / 2
	}
	return max(1, size)
}
func (h *header) LevelWidth(level int) int {
	w, _, _ := windowSize(h.dataWindow)
	return h.levelSize(w, level)
}
func (h *header) LevelHeight(level int) int {
	_, ht, _ := windowSize(h.dataWindow)
	return h.levelSize(ht, level)
}
func (h *header) NumXTiles(level int) int {
	return (h.LevelWidth(level) + int(h.tiles.XSize) - 1) / int(h.tiles.XSize)
}
func (h *header) NumYTiles(level int) int {
	return (h.LevelHeight(level) + int(h.tiles.YSize) - 1) / int(h.tiles.YSize)
}
func (h *header) ChunksInFile() int {
	if !h.IsTiled() {
		_, ht, _ := windowSize(h.dataWindow)
		step := h.compression.ScanlinesPerChunk()
		return (ht + step - 1) / step
	}
	count := 0
	for ly := 0; ly < h.NumYLevels(); ly++ {
		for lx := 0; lx < h.NumXLevels(); lx++ {
			if h.tiles.Mode == levelMipmap && lx != ly {
				continue
			}
			count += h.NumXTiles(lx) * h.NumYTiles(ly)
		}
	}
	return count
}

func parseHeader(attrs map[string]attribute) (*header, error) {
	h := &header{attrs: attrs}
	for name, n := range map[string]int{"compression": 1, "dataWindow": 16, "displayWindow": 16, "lineOrder": 1, "pixelAspectRatio": 4, "screenWindowCenter": 8, "screenWindowWidth": 4} {
		if len(attrs[name].Value) != n {
			return nil, errors.New("invalid OpenEXR attribute size: " + name)
		}
	}
	readBox := func(b []byte) box2i {
		return box2i{point{int32(binary.LittleEndian.Uint32(b)), int32(binary.LittleEndian.Uint32(b[4:]))}, point{int32(binary.LittleEndian.Uint32(b[8:])), int32(binary.LittleEndian.Uint32(b[12:]))}}
	}
	h.dataWindow = readBox(attrs["dataWindow"].Value)
	h.displayWindow = readBox(attrs["displayWindow"].Value)
	h.compression = compressionType(attrs["compression"].Value[0])
	h.lineOrder = attrs["lineOrder"].Value[0]
	for _, name := range []string{"pixelAspectRatio", "screenWindowCenter", "screenWindowWidth"} {
		b := attrs[name].Value
		for len(b) > 0 {
			v := math.Float32frombits(binary.LittleEndian.Uint32(b))
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || (name == "pixelAspectRatio" && v <= 0) || (name == "screenWindowWidth" && v < 0) {
				return nil, errors.New("invalid OpenEXR viewing attribute")
			}
			b = b[4:]
		}
	}
	if a, ok := attrs["tiles"]; ok {
		if len(a.Value) != 9 {
			return nil, errors.New("invalid OpenEXR tile description size")
		}
		b := a.Value
		h.tiles = &tileDescription{binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]), b[8] & 15, b[8] >> 4}
	}
	b := attrs["channels"].Value
	seen := map[string]bool{}
	for {
		end := bytes.IndexByte(b, 0)
		if end < 0 || end > 255 {
			return nil, errors.New("invalid OpenEXR channel name")
		}
		if end == 0 {
			if len(b) != 1 || len(h.channels) == 0 {
				return nil, errors.New("invalid OpenEXR channel list")
			}
			break
		}
		name := string(b[:end])
		b = b[end+1:]
		if len(b) < 16 || seen[name] || len(h.channels) >= 64 {
			return nil, errors.New("invalid OpenEXR channel list")
		}
		if b[4] > 1 {
			return nil, errors.New("invalid OpenEXR channel linear flag")
		}
		seen[name] = true
		h.channels = append(h.channels, channel{name, pixelType(binary.LittleEndian.Uint32(b)), b[4] != 0, int32(binary.LittleEndian.Uint32(b[8:])), int32(binary.LittleEndian.Uint32(b[12:]))})
		b = b[16:]
	}
	slices.SortFunc(h.channels, func(a, b channel) int { return strings.Compare(a.Name, b.Name) })
	return h, nil
}
