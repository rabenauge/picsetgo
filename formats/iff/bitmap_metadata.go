package iff

import (
	"encoding/binary"
	"fmt"
	"math"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

var bitmapTextProperties = [...]struct{ id, key string }{
	{"NAME", "title"},
	{"AUTH", "author"},
	{"(c) ", "copyright"},
}

func (p *parsed) addBitmapMetadata(meta map[string]any) {
	meta["xAspect"] = int(p.head.XAspect)
	meta["yAspect"] = int(p.head.YAspect)
	if p.grab != nil {
		meta["grabX"], meta["grabY"] = p.grab.X, p.grab.Y
	}
	if len(p.annotations) > 0 {
		meta["annotations"] = p.annotations
	}
	for _, property := range bitmapTextProperties {
		if value, ok := p.textProperties[property.id]; ok {
			meta[property.key] = value
		}
	}
}

type bitmapExportMetadata struct {
	xAspect, yAspect byte
	hasAspect        bool
	chunks           []planar.Chunk
}

func exportBitmapMetadata(meta map[string]any) (bitmapExportMetadata, error) {
	var m bitmapExportMetadata
	x, haveX := meta["xAspect"]
	y, haveY := meta["yAspect"]
	if haveX || haveY {
		x, okX := x.(int)
		y, okY := y.(int)
		if !okX || !okY || x < 0 || x > 255 || y < 0 || y > 255 {
			return m, nativeexport.InvalidOptions("ILBM xAspect and yAspect must both be integers in the range 0 to 255")
		}
		m.xAspect, m.yAspect, m.hasAspect = byte(x), byte(y), true
	}
	gx, haveGX := meta["grabX"]
	gy, haveGY := meta["grabY"]
	if haveGX || haveGY {
		x, okX := gx.(int)
		y, okY := gy.(int)
		if !okX || !okY || x < math.MinInt16 || x > math.MaxInt16 || y < math.MinInt16 || y > math.MaxInt16 {
			return m, nativeexport.InvalidOptions("ILBM grabX and grabY must both be signed 16-bit integers")
		}
		data := binary.BigEndian.AppendUint16(nil, uint16(x))
		data = binary.BigEndian.AppendUint16(data, uint16(y))
		m.chunks = append(m.chunks, planar.Chunk{ID: "GRAB", Data: data})
	}
	if value := meta["annotations"]; value != nil {
		annotations, ok := value.([]string)
		if !ok {
			return m, nativeexport.InvalidOptions("ILBM annotations must be a slice of strings")
		}
		for _, annotation := range annotations {
			m.chunks = append(m.chunks, planar.Chunk{ID: "ANNO", Data: []byte(annotation)})
		}
	}
	for _, property := range bitmapTextProperties {
		if value, present := meta[property.key]; present {
			text, ok := value.(string)
			if !ok {
				return m, nativeexport.InvalidOptions(fmt.Sprintf("ILBM %s must be a string", property.key))
			}
			m.chunks = append(m.chunks, planar.Chunk{ID: property.id, Data: []byte(text)})
		}
	}
	return m, nil
}

func (m bitmapExportMetadata) aspect(fallbackX, fallbackY byte) (byte, byte) {
	if m.hasAspect {
		return m.xAspect, m.yAspect
	}
	return fallbackX, fallbackY
}
