package openexr

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	magic        = 20000630
	flagTiled    = 1 << 9
	flagLongName = 1 << 10
	flagDeep     = 1 << 11
	flagMulti    = 1 << 12

	maxHeaderBytes = 16 << 20
	maxAttributes  = 16384
	maxParts       = 1024
)

var little = binary.LittleEndian

type attribute struct {
	name, kind string
	value      []byte
	start, end int
}

type partHeader struct {
	attrs         []attribute
	start, end    int
	width, height int
	minY          int64
	kind          string
	tiled, deep   bool
	compression   byte
	tiles         []byte
	explicitCount uint32
}

type header struct {
	flags     uint32
	end       int
	attrCount int
	parts     []partHeader
}

type headerReader struct {
	r         io.Reader
	offset    int
	nameLimit int
	nameBytes [256]byte
}

func (r *headerReader) read(dst []byte) error {
	if len(dst) > maxHeaderBytes-r.offset {
		return fmt.Errorf("%w: OpenEXR header exceeds size limit", metadata.ErrUnsupported)
	}
	if _, err := io.ReadFull(r.r, dst); err != nil {
		return err
	}
	r.offset += len(dst)
	return nil
}

func (r *headerReader) name() (string, error) {
	for i := 0; i <= r.nameLimit; i++ {
		if err := r.read(r.nameBytes[i : i+1]); err != nil {
			return "", err
		}
		if r.nameBytes[i] == 0 {
			return string(r.nameBytes[:i]), nil
		}
	}
	return "", errors.New("OpenEXR attribute name or type exceeds name limit")
}

func readHeader(ctx context.Context, src io.Reader) (*header, error) {
	if src == nil {
		return nil, errors.New("OpenEXR: missing input stream")
	}
	r := headerReader{r: streamio.WithContext(ctx, src), nameLimit: 31}
	var prefix [8]byte
	if err := r.read(prefix[:]); err != nil {
		return nil, fmt.Errorf("OpenEXR signature: %w", err)
	}
	if little.Uint32(prefix[:]) != magic {
		return nil, errors.New("invalid OpenEXR signature")
	}
	version := little.Uint32(prefix[4:])
	const supported = 255 | flagTiled | flagLongName | flagDeep | flagMulti
	if version&255 != 2 || version & ^uint32(supported) != 0 {
		return nil, fmt.Errorf("%w: OpenEXR version or flags 0x%x", metadata.ErrUnsupported, version)
	}
	if version&flagTiled != 0 && version&(flagMulti|flagDeep) != 0 {
		return nil, errors.New("invalid OpenEXR tiled flag for multipart or deep file")
	}
	if version&flagLongName != 0 {
		r.nameLimit = 255
	}

	h := &header{flags: version &^ 255}
	partNames := make(map[string]bool)
	for {
		p, name, err := r.part(h)
		if err != nil {
			return nil, fmt.Errorf("OpenEXR part %d: %w", len(h.parts), err)
		}
		if len(p.attrs) == 0 {
			if len(h.parts) == 0 {
				return nil, errors.New("OpenEXR has no part header")
			}
			break // Multipart files end their header list with an empty header.
		}
		if len(h.parts) == maxParts {
			return nil, fmt.Errorf("%w: too many OpenEXR parts", metadata.ErrUnsupported)
		}
		if h.flags&flagMulti != 0 {
			if partNames[name] {
				return nil, fmt.Errorf("duplicate OpenEXR part name %q", name)
			}
			partNames[name] = true
		}
		h.parts = append(h.parts, p)
		if h.flags&flagMulti == 0 {
			break
		}
	}
	h.end = r.offset
	return h, ctx.Err()
}

func (r *headerReader) part(h *header) (partHeader, string, error) {
	p := partHeader{start: r.offset}
	names := make(map[string]attribute)
	for {
		start := r.offset
		name, err := r.name()
		if err != nil {
			return p, "", err
		}
		if name == "" {
			p.end = start
			break
		}
		if _, exists := names[name]; exists {
			return p, "", fmt.Errorf("duplicate attribute %q", name)
		}
		if h.attrCount == maxAttributes {
			return p, "", fmt.Errorf("%w: too many OpenEXR attributes", metadata.ErrUnsupported)
		}
		kind, err := r.name()
		if err != nil {
			return p, "", err
		}
		if kind == "" {
			return p, "", fmt.Errorf("missing type for %q", name)
		}
		var size [4]byte
		if err := r.read(size[:]); err != nil {
			return p, "", err
		}
		n := little.Uint32(size[:])
		if n > math.MaxInt32 {
			return p, "", fmt.Errorf("negative size for %q", name)
		}
		if n > uint32(maxHeaderBytes-r.offset) {
			return p, "", fmt.Errorf("%w: OpenEXR attribute %q exceeds header limit", metadata.ErrUnsupported, name)
		}
		value := make([]byte, int(n))
		if err := r.read(value); err != nil {
			return p, "", err
		}
		a := attribute{name: name, kind: kind, value: value, start: start, end: r.offset}
		p.attrs = append(p.attrs, a)
		names[name] = a
		h.attrCount++
	}
	if len(p.attrs) == 0 {
		return p, "", nil
	}
	if err := p.classify(h.flags, names); err != nil {
		return p, "", err
	}
	return p, string(names["name"].value), nil
}

func dimensions(window []byte) (width, height int64) {
	x := int64(int32(little.Uint32(window)))
	y := int64(int32(little.Uint32(window[4:])))
	return int64(int32(little.Uint32(window[8:]))) - x + 1, int64(int32(little.Uint32(window[12:]))) - y + 1
}

func (p *partHeader) classify(flags uint32, attrs map[string]attribute) error {
	for _, spec := range [...]struct {
		name, kind string
		size       int
	}{
		{"channels", "chlist", -1}, {"compression", "compression", 1},
		{"dataWindow", "box2i", 16}, {"displayWindow", "box2i", 16},
		{"lineOrder", "lineOrder", 1}, {"pixelAspectRatio", "float", 4},
		{"screenWindowCenter", "v2f", 8}, {"screenWindowWidth", "float", 4},
	} {
		a := attrs[spec.name]
		if a.kind != spec.kind || len(a.value) == 0 || (spec.size >= 0 && len(a.value) != spec.size) {
			return fmt.Errorf("missing or invalid %q attribute", spec.name)
		}
	}
	window := attrs["dataWindow"].value
	w, h := dimensions(window)
	displayW, displayH := dimensions(attrs["displayWindow"].value)
	if w <= 0 || h <= 0 || w > math.MaxInt32 || h > math.MaxInt32 || displayW <= 0 || displayH <= 0 {
		return errors.New("invalid OpenEXR window dimensions")
	}
	p.width, p.height = int(w), int(h)
	p.minY = int64(int32(little.Uint32(window[4:])))
	p.compression = attrs["compression"].value[0]

	hasPartType := flags&(flagDeep|flagMulti) != 0
	if a, ok := attrs["type"]; ok {
		if a.kind != "string" {
			return errors.New("invalid OpenEXR part type attribute")
		}
		p.kind = string(a.value)
	} else if hasPartType {
		return errors.New("missing OpenEXR part type")
	} else if flags&flagTiled != 0 {
		p.kind = "tiledimage"
	} else {
		p.kind = "scanlineimage"
	}

	switch p.kind {
	case "scanlineimage":
	case "tiledimage":
		p.tiled = true
	case "deepscanline":
		p.deep = true
	case "deeptile":
		p.deep, p.tiled = true, true
	default:
		return fmt.Errorf("%w: OpenEXR part type %q", metadata.ErrUnsupported, p.kind)
	}
	if (p.deep && flags&flagDeep == 0) || (flags&flagMulti == 0 &&
		(p.deep != (flags&flagDeep != 0) || (!p.deep && p.tiled != (flags&flagTiled != 0)))) {
		return errors.New("OpenEXR part type conflicts with version flags")
	}
	// Reference OpenEXR writers can emit single-part deep files without a name.
	if flags&flagMulti != 0 && attrs["name"].kind != "string" {
		return errors.New("missing or invalid OpenEXR part name")
	}
	if a, ok := attrs["version"]; ok || p.deep {
		if a.kind != "int" || len(a.value) != 4 || little.Uint32(a.value) != 1 {
			return fmt.Errorf("%w: OpenEXR part version", metadata.ErrUnsupported)
		}
	}
	if a, ok := attrs["chunkCount"]; ok || hasPartType {
		if a.kind != "int" || len(a.value) != 4 {
			return errors.New("missing or invalid OpenEXR chunk count")
		}
		p.explicitCount = little.Uint32(a.value)
		if p.explicitCount == 0 || p.explicitCount > math.MaxInt32 {
			return errors.New("invalid OpenEXR chunk count")
		}
	}
	if p.tiled {
		a := attrs["tiles"]
		if a.kind != "tiledesc" || len(a.value) != 9 || little.Uint32(a.value) == 0 ||
			little.Uint32(a.value[4:]) == 0 || a.value[8]&15 > 2 || a.value[8]>>4 > 1 {
			return errors.New("missing or invalid OpenEXR tile description")
		}
		p.tiles = a.value
	}
	if order := attrs["lineOrder"].value[0]; order > 2 || (order == 2 && !p.tiled) {
		return errors.New("invalid OpenEXR line order")
	}
	return nil
}
