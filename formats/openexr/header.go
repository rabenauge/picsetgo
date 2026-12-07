package openexr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const maxHeaderBytes = 1 << 20

// readHeader reads a bounded header without accessing pixels or the filesystem.
func readHeader(r io.Reader) ([]byte, *header, error) {
	if r == nil {
		return nil, nil, errors.New("nil OpenEXR reader")
	}
	data := make([]byte, 8)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, nil, err
	}
	if !bytes.Equal(data[:4], []byte{0x76, 0x2f, 0x31, 1}) {
		return nil, nil, errors.New("not an OpenEXR image")
	}
	version := binary.LittleEndian.Uint32(data[4:])
	if version&255 != 2 || version & ^uint32(0x1f00|255) != 0 {
		return nil, nil, errors.New("unsupported OpenEXR version or flags")
	}
	if version&(0x800|0x1000) != 0 {
		return nil, nil, errors.New("OpenEXR deep and multipart images are not supported")
	}
	// Bit 8 is reserved, unlike the tiled/long-name/deep/multipart flags.
	if version&0x100 != 0 {
		return nil, nil, errors.New("invalid OpenEXR flags")
	}
	readString := func() (string, error) {
		start := len(data)
		for len(data) < maxHeaderBytes && len(data)-start <= 255 {
			var b [1]byte
			if _, err := io.ReadFull(r, b[:]); err != nil {
				return "", err
			}
			data = append(data, b[0])
			if b[0] == 0 {
				return string(data[start : len(data)-1]), nil
			}
		}
		return "", errors.New("OpenEXR header/name limit exceeded")
	}
	types := make(map[string]string)
	attrs := make(map[string]attribute)
	for {
		name, err := readString()
		if err != nil {
			return nil, nil, err
		}
		if name == "" {
			break
		}
		if _, ok := types[name]; ok {
			return nil, nil, fmt.Errorf("duplicate OpenEXR attribute %q", name)
		}
		if len(types) >= 256 {
			return nil, nil, errors.New("OpenEXR attribute count limit exceeded")
		}
		kind, err := readString()
		if err != nil {
			return nil, nil, err
		}
		types[name] = kind
		var size [4]byte
		if _, err = io.ReadFull(r, size[:]); err != nil {
			return nil, nil, err
		}
		n := uint64(binary.LittleEndian.Uint32(size[:]))
		remaining := maxHeaderBytes - len(data) - 4
		if remaining < 0 || n > uint64(remaining) {
			return nil, nil, errors.New("OpenEXR header size limit exceeded")
		}
		data = append(data, size[:]...)
		start := len(data)
		data = append(data, make([]byte, int(n))...)
		if _, err = io.ReadFull(r, data[start:]); err != nil {
			return nil, nil, err
		}
		attrs[name] = attribute{Type: kind, Value: data[start:]}
		// Check preview dimensions in unsigned arithmetic, also on 32-bit targets.
		if kind == "preview" {
			payload := data[start:]
			if len(payload) < 8 || (len(payload)-8)%4 != 0 {
				return nil, nil, errors.New("invalid OpenEXR preview attribute")
			}
			width := uint64(binary.LittleEndian.Uint32(payload))
			height := uint64(binary.LittleEndian.Uint32(payload[4:]))
			if width*height != uint64((len(payload)-8)/4) {
				return nil, nil, errors.New("OpenEXR preview size exceeds attribute bounds")
			}
		}
	}
	for name, kind := range map[string]string{"channels": "chlist", "compression": "compression", "dataWindow": "box2i", "displayWindow": "box2i", "lineOrder": "lineOrder", "pixelAspectRatio": "float", "screenWindowCenter": "v2f", "screenWindowWidth": "float"} {
		if types[name] != kind {
			return nil, nil, fmt.Errorf("missing or invalid OpenEXR %s attribute", name)
		}
	}
	if kind, ok := types["tiles"]; ok && kind != "tiledesc" {
		return nil, nil, errors.New("invalid OpenEXR tiles attribute")
	}
	h, err := parseHeader(attrs)
	if err != nil {
		return nil, nil, err
	}
	if err = validateHeader(h, version&0x200 != 0); err != nil {
		return nil, nil, err
	}
	return data, h, nil
}

func windowSize(w box2i) (int, int, error) {
	width := int64(w.Max.X) - int64(w.Min.X) + 1
	height := int64(w.Max.Y) - int64(w.Min.Y) + 1
	// Max+1 must also fit in a 32-bit int for loops and image.Rectangle.
	if width < 1 || height < 1 || width > 65536 || height > 65536 || w.Max.X == math.MaxInt32 || w.Max.Y == math.MaxInt32 {
		return 0, 0, errors.New("OpenEXR window exceeds dimension limits")
	}
	return int(width), int(height), nil
}

func validateHeader(h *header, tiled bool) error {
	width, height, err := windowSize(h.DataWindow())
	if err != nil {
		return err
	}
	if _, _, err = windowSize(h.DisplayWindow()); err != nil {
		return err
	}
	if err = imagelimit.Dimensions(width, height); err != nil {
		return err
	}
	if h.IsTiled() != tiled {
		return errors.New("inconsistent OpenEXR tile flag and header")
	}
	if attr := h.Get("type"); attr != nil {
		want := "scanlineimage"
		if tiled {
			want = "tiledimage"
		}
		if attr.Type != attrString || string(attr.Value) != want {
			return errors.New("unsupported or inconsistent OpenEXR part type")
		}
	}
	if h.Compression() > compressionDWAB {
		return errors.New("unsupported OpenEXR compression (HTJ2K is not enabled)")
	}
	if h.LineOrder() > lineOrderRandom || (!tiled && h.LineOrder() == lineOrderRandom) {
		return errors.New("invalid OpenEXR line order")
	}
	cl := h.Channels()
	if cl.Len() > 64 {
		return errors.New("OpenEXR channel count limit exceeded")
	}
	bytesPerPixel := 16 // up to four selected FLOAT planes
	for i := 0; i < cl.Len(); i++ {
		ch := cl.At(i)
		if ch.Type.Size() == 0 {
			return errors.New("invalid OpenEXR channel type")
		}
		if ch.XSampling != 1 || ch.YSampling != 1 {
			return errors.New("subsampled OpenEXR channels are not supported")
		}
		bytesPerPixel += ch.Type.Size()
	}
	// Account for selected FLOAT output and all decompressed source channels.
	if _, err = imagelimit.Bytes(width, height, bytesPerPixel); err != nil {
		return err
	}
	if tiled {
		td := h.TileDescription()
		if td == nil || td.XSize == 0 || td.YSize == 0 || td.XSize > 65536 || td.YSize > 65536 || td.Mode > levelRipmap || td.RoundingMode > roundUp {
			return errors.New("invalid OpenEXR tile description")
		}
	}
	return nil
}

func selectChannels(h *header) ([4]string, error) {
	var empty [4]string
	cl := h.Channels()
	available := make(map[string]bool)
	layers := make(map[string]bool)
	for i := 0; i < cl.Len(); i++ {
		ch := cl.At(i)
		available[ch.Name] = true
		prefix := ""
		if j := strings.LastIndexByte(ch.Name, '.'); j >= 0 {
			prefix = ch.Name[:j+1]
		}
		layers[prefix] = true
	}
	selectLayer := func(prefix string) [4]string {
		names := [4]string{prefix + "R", prefix + "G", prefix + "B", prefix + "A"}
		if !available[names[0]] || !available[names[1]] || !available[names[2]] {
			if !available[prefix+"Y"] || available[prefix+"RY"] || available[prefix+"BY"] {
				return empty
			}
			names[0], names[1], names[2] = prefix+"Y", prefix+"Y", prefix+"Y"
		}
		if !available[names[3]] {
			names[3] = ""
		}
		return names
	}
	names := selectLayer("")
	if names == empty {
		for layer := range layers {
			candidate := selectLayer(layer)
			if candidate == empty {
				continue
			}
			if names != empty {
				return empty, errors.New("multiple OpenEXR color layers; no unprefixed RGB or Y layer")
			}
			names = candidate
		}
	}
	if names == empty {
		return empty, errors.New("OpenEXR requires RGB or luminance Y channels (YC is not supported)")
	}
	for i := 0; i < cl.Len(); i++ {
		ch := cl.At(i)
		for _, name := range names {
			if ch.Name == name && ch.Type == pixelUint {
				return empty, errors.New("OpenEXR color/alpha channels must be HALF or FLOAT")
			}
		}
	}
	return names, nil
}
