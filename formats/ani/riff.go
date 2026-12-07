package ani

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// The GIF importer uses the same limit on retained animation frames.
const maxFrames = 4096

type animationFile struct {
	icons       [][]byte
	sequence    []int
	rates       []uint32
	defaultRate uint32
	delays      []int
}

func parse(data []byte) (*animationFile, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	if !(Decoder{}).Match(data) {
		return nil, errors.New("not a RIFF ACON animated cursor")
	}
	size := uint64(binary.LittleEndian.Uint32(data[4:]))
	if size < 4 || size > uint64(len(data)-8) {
		return nil, errors.New("invalid ANI RIFF size")
	}
	var header, rate, seq, frames []byte
	err := walkChunks(data[12:8+size], func(id string, payload []byte) error {
		var dst *[]byte
		switch id {
		case "anih":
			dst = &header
		case "rate":
			dst = &rate
		case "seq ":
			dst = &seq
		case "LIST":
			if len(payload) < 4 {
				return errors.New("truncated ANI LIST type")
			}
			if string(payload[:4]) != "fram" {
				return nil
			}
			dst = &frames
			payload = payload[4:]
		default:
			return nil
		}
		if *dst != nil {
			return fmt.Errorf("duplicate ANI %q chunk", id)
		}
		*dst = payload
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(header) != 36 || binary.LittleEndian.Uint32(header) != 36 {
		return nil, errors.New("invalid or missing 36-byte ANI header")
	}
	n := binary.LittleEndian.Uint32(header[4:])
	steps := binary.LittleEndian.Uint32(header[8:])
	flags := binary.LittleEndian.Uint32(header[32:])
	if n == 0 || n > maxFrames || steps == 0 || steps > maxFrames {
		return nil, fmt.Errorf("invalid ANI frame or step count %d/%d (limit %d)", n, steps, maxFrames)
	}
	if flags&1 == 0 || flags&^3 != 0 {
		return nil, fmt.Errorf("unsupported ANI flags %#x (requires embedded ICO or CUR frames)", flags)
	}
	if seq == nil && (flags&2 != 0 || steps > n) {
		return nil, errors.New("missing ANI sequence table")
	}
	if seq != nil && len(seq) != int(steps)*4 || rate != nil && len(rate) != int(steps)*4 {
		return nil, errors.New("ANI sequence or rate table length differs from step count")
	}
	a := &animationFile{defaultRate: binary.LittleEndian.Uint32(header[28:])}
	err = walkChunks(frames, func(id string, payload []byte) error {
		if id == "icon" {
			if len(a.icons) == int(n) {
				return errors.New("too many ANI icon chunks")
			}
			a.icons = append(a.icons, payload)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(a.icons) != int(n) {
		return nil, fmt.Errorf("expected %d ANI icon chunks, found %d", n, len(a.icons))
	}
	a.sequence = make([]int, steps)
	a.rates = make([]uint32, steps)
	a.delays = make([]int, steps)
	var ticks, prevCS uint64
	for i := range a.sequence {
		index := uint32(i)
		if seq != nil {
			index = binary.LittleEndian.Uint32(seq[i*4:])
		}
		if index >= n {
			return nil, fmt.Errorf("ANI step %d references missing frame %d", i, index)
		}
		a.sequence[i] = int(index)
		a.rates[i] = a.defaultRate
		if rate != nil {
			a.rates[i] = binary.LittleEndian.Uint32(rate[i*4:])
		}
		// Round the elapsed time once per step, so one-jiffy frames
		// alternate between one and two centiseconds without drifting.
		ticks += uint64(a.rates[i])
		cs := (ticks*5 + 1) / 3
		if cs-prevCS > math.MaxInt {
			return nil, fmt.Errorf("ANI step %d delay exceeds int range", i)
		}
		a.delays[i] = int(cs - prevCS)
		prevCS = cs
	}
	return a, nil
}

func walkChunks(data []byte, visit func(string, []byte) error) error {
	for len(data) > 0 {
		if len(data) < 8 {
			return errors.New("truncated ANI chunk header")
		}
		size := uint64(binary.LittleEndian.Uint32(data[4:]))
		padded := size + size%2
		if padded > uint64(len(data)-8) {
			return fmt.Errorf("ANI chunk %.4q exceeds parent bounds", data[:4])
		}
		if err := visit(string(data[:4]), data[8:8+size]); err != nil {
			return err
		}
		data = data[8+padded:]
	}
	return nil
}
