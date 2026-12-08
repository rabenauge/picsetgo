package avif

import (
	"encoding/binary"
	"errors"
	"image"
	"sync"
)

// gav1d returns associated samples as NRGBA without interpreting the
// HEIF prem reference. Check the primary item's reference, not arbitrary bytes
// in the compressed payload or references belonging to other images.
func premultipliedAlpha(data []byte) (bool, error) {
	var meta, refs []byte
	var primary uint32
	err := eachBox(data, func(kind string, payload []byte) error {
		if kind == "meta" {
			meta = payload
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	if len(meta) < 4 {
		return false, errors.New("invalid AVIF meta box")
	}
	err = eachBox(meta[4:], func(kind string, payload []byte) error {
		switch kind {
		case "pitm":
			if len(payload) < 6 || payload[0] > 1 {
				return errors.New("invalid AVIF pitm box")
			}
			if payload[0] == 0 {
				primary = uint32(binary.BigEndian.Uint16(payload[4:]))
			} else {
				if len(payload) < 8 {
					return errors.New("invalid AVIF pitm box")
				}
				primary = binary.BigEndian.Uint32(payload[4:])
			}
		case "iref":
			refs = payload
		}
		return nil
	})
	if err != nil || len(refs) == 0 {
		return false, err
	}
	if len(refs) < 4 || refs[0] > 1 {
		return false, errors.New("invalid AVIF iref box")
	}
	associated := false
	err = eachBox(refs[4:], func(kind string, payload []byte) error {
		if kind != "prem" {
			return nil
		}
		idSize := 2
		if refs[0] == 1 {
			idSize = 4
		}
		if len(payload) < idSize+2 {
			return errors.New("invalid AVIF prem reference")
		}
		id := uint32(binary.BigEndian.Uint16(payload))
		if idSize == 4 {
			id = binary.BigEndian.Uint32(payload)
		}
		count := int(binary.BigEndian.Uint16(payload[idSize:]))
		if count != 1 || len(payload) != idSize+2+count*idSize {
			return errors.New("invalid AVIF prem reference")
		}
		associated = associated || (primary != 0 && id == primary)
		return nil
	})
	return associated, err
}

// eachBox visits one level of ISO BMFF boxes, including extended and EOF sizes.
func eachBox(data []byte, visit func(string, []byte) error) error {
	for len(data) != 0 {
		if len(data) < 8 {
			return errors.New("truncated AVIF box")
		}
		size, header := uint64(binary.BigEndian.Uint32(data)), 8
		switch size {
		case 0:
			size = uint64(len(data))
		case 1:
			if len(data) < 16 {
				return errors.New("truncated AVIF extended box")
			}
			size, header = binary.BigEndian.Uint64(data[8:]), 16
		}
		if size < uint64(header) || size > uint64(len(data)) {
			return errors.New("invalid AVIF box size")
		}
		if err := visit(string(data[4:8]), data[header:int(size)]); err != nil {
			return err
		}
		data = data[int(size):]
	}
	return nil
}

// An 8-bit channel and alpha have only 65536 possible combinations.
var straight8 = sync.OnceValue(func() *[256][256]byte {
	table := new([256][256]byte)
	for a := range table {
		for v := range table[a] {
			table[a][v] = byte(straightChannel(uint32(v), uint32(a), 255))
		}
	}
	return table
})

func straightenAlpha(img image.Image) {
	switch img := img.(type) {
	case *image.NRGBA:
		table := straight8()
		width := img.Rect.Dx() * 4
		for y := range img.Rect.Dy() {
			row := img.Pix[y*img.Stride:][:width]
			for i := 0; i < width; i += 4 {
				p := row[i:][:4]
				if p[3] != 255 {
					channels := &table[p[3]]
					p[0], p[1], p[2] = channels[p[0]], channels[p[1]], channels[p[2]]
				}
			}
		}
	case *image.NRGBA64:
		width := img.Rect.Dx() * 8
		for y := range img.Rect.Dy() {
			row := img.Pix[y*img.Stride:][:width]
			for i := 0; i < width; i += 8 {
				p := row[i:][:8]
				a := uint32(binary.BigEndian.Uint16(p[6:]))
				if a != 65535 {
					for c := 0; c < 6; c += 2 {
						v := binary.BigEndian.Uint16(p[c:])
						binary.BigEndian.PutUint16(p[c:], uint16(straightChannel(uint32(v), a, 65535)))
					}
				}
			}
		}
	}
}

// Lossy coding can leave a color channel slightly above alpha. Saturate it
// instead of letting conversion back to 8/16 bits wrap to a dark value.
func straightChannel(value, alpha, maximum uint32) uint32 {
	if alpha == 0 {
		return 0
	}
	if value >= alpha {
		return maximum
	}
	return value * maximum / alpha
}
