package jpegxl

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo/internal/gojxl/jxl"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// DecodeConfig reports the displayed dimensions and color model of a JPEG XL
// image from the codestream header, without decoding frame data or ICC profiles.
func DecodeConfig(r io.Reader) (image.Config, error) {
	if r == nil {
		return image.Config{}, errors.New("jpegxl: nil reader")
	}
	input := configInput{r: r, remaining: imagelimit.MaxBytes}
	var signature [12]byte
	prefix := signature[:2]
	if _, err := io.ReadFull(&input, prefix); err != nil {
		return image.Config{}, err
	}

	var codestream io.Reader = &input
	if !jxl.IsJXL(prefix) {
		if signature[0] != 0 || signature[1] != 0 {
			return image.Config{}, jxl.ErrNotJXL
		}
		if _, err := io.ReadFull(&input, signature[2:]); err != nil {
			return image.Config{}, configUnexpectedEOF(err)
		}
		if !jxl.IsJXL(signature[:]) {
			return image.Config{}, jxl.ErrNotJXL
		}
		codestream = &configBoxes{input: &input}
		prefix = nil
	}
	header, err := probeConfigHeader(codestream, prefix)
	if err != nil {
		return image.Config{}, fmt.Errorf("JPEG XL image header: %w", err)
	}
	if err := checkHeader(header); err != nil {
		return image.Config{}, err
	}
	width, height := header.OrientedSize()
	return image.Config{ColorModel: rasterModel(header), Width: width, Height: height}, nil
}

func probeConfigHeader(r io.Reader, prefix []byte) (*jxl.ImageHeader, error) {
	const smallProbe = 16
	const maxHeaderBytes = 1 << 20
	for len(prefix) < maxHeaderBytes {
		prev := len(prefix)
		// Ordinary headers fit within a few bytes. Probe exactly one byte
		// at a time there, then use geometric growth for extended headers.
		end := prev + 1
		if prev >= smallProbe {
			end = min(prev*2, maxHeaderBytes)
		}
		prefix = append(prefix, make([]byte, end-prev)...)
		n, readErr := io.ReadFull(r, prefix[prev:])
		prefix = prefix[:prev+n]
		if len(prefix) >= 2 {
			header, err := jxl.ReadImageHeader(prefix)
			if !errors.Is(err, io.ErrUnexpectedEOF) {
				return header, err
			}
		}
		if readErr != nil {
			return nil, configUnexpectedEOF(readErr)
		}
	}
	return nil, fmt.Errorf("%w: JPEG XL configuration header exceeds %d bytes", jxl.ErrLimit, maxHeaderBytes)
}

// configInput accounts for all container bytes, including skipped metadata.
type configInput struct {
	r         io.Reader
	remaining int64
}

func (r *configInput) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.remaining == 0 {
		return 0, imagelimit.ErrInputTooLarge
	}
	p = p[:min(int64(len(p)), r.remaining)]
	for range 100 {
		n, err := r.r.Read(p)
		if n > 0 || err != nil {
			r.remaining -= int64(n)
			return n, err
		}
	}
	return 0, io.ErrNoProgress
}

func (r *configInput) readBox() (kind string, payload int64, err error) {
	var box [8]byte
	if _, err = io.ReadFull(r, box[:]); err != nil {
		return "", 0, configUnexpectedEOF(err)
	}
	kind = string(box[4:])
	size := uint64(binary.BigEndian.Uint32(box[:4]))
	headerBytes := uint64(8)
	switch size {
	case 0:
		return kind, -1, nil // A size of 0 extends this final box to EOF.
	case 1:
		if _, err = io.ReadFull(r, box[:]); err != nil {
			return "", 0, configUnexpectedEOF(err)
		}
		size = binary.BigEndian.Uint64(box[:])
		headerBytes = 16
	}
	if size < headerBytes {
		return "", 0, fmt.Errorf("%w: box %q is smaller than its header", jxl.ErrInvalid, kind)
	}
	if size-headerBytes > uint64(r.remaining) {
		return "", 0, fmt.Errorf("%w: JPEG XL box %q", imagelimit.ErrInputTooLarge, kind)
	}
	return kind, int64(size - headerBytes), nil
}

// configBoxes presents the codestream bytes without joining whole jxlp boxes.
// It stops after the header, so it only checks boxes traversed to reach it.
type configBoxes struct {
	input     *configInput
	payload   int64
	last      bool
	nextIndex uint32
	count     int
}

func (r *configBoxes) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for r.payload == 0 {
		if r.last {
			return 0, io.EOF
		}
		if err := r.nextBox(); err != nil {
			return 0, err
		}
	}
	if r.payload < 0 {
		return r.input.Read(p)
	}
	p = p[:min(int64(len(p)), r.payload)]
	n, err := r.input.Read(p)
	r.payload -= int64(n)
	if r.payload > 0 {
		err = configUnexpectedEOF(err)
	}
	return n, err
}

func (r *configBoxes) nextBox() error {
	// Match the whole-file decoder's framing limit before repeatedly scanning
	// metadata or empty fragments on a forward-only input.
	if r.count >= 1<<16 {
		return fmt.Errorf("%w: too many JPEG XL boxes", jxl.ErrLimit)
	}
	r.count++
	kind, payload, err := r.input.readBox()
	if err != nil {
		return err
	}
	switch kind {
	case "jxlc":
		if r.nextIndex != 0 {
			return fmt.Errorf("%w: JPEG XL container has both jxlc and jxlp", jxl.ErrInvalid)
		}
		r.payload, r.last = payload, true
	case "jxlp":
		if payload >= 0 && payload < 4 {
			return fmt.Errorf("%w: short JPEG XL fragment index", jxl.ErrInvalid)
		}
		var indexBytes [4]byte
		if _, err := io.ReadFull(r.input, indexBytes[:]); err != nil {
			return configUnexpectedEOF(err)
		}
		index := binary.BigEndian.Uint32(indexBytes[:])
		if index&0x7fffffff != r.nextIndex {
			return fmt.Errorf("%w: out-of-order JPEG XL fragment", jxl.ErrInvalid)
		}
		r.nextIndex++
		r.last = index>>31 != 0
		if payload >= 0 {
			payload -= 4
		} else if !r.last {
			return fmt.Errorf("%w: unbounded JPEG XL fragment is not last", jxl.ErrInvalid)
		}
		r.payload = payload
	default:
		if kind == "jxll" && payload != 1 {
			return fmt.Errorf("%w: invalid JPEG XL level box length", jxl.ErrInvalid)
		}
		if payload < 0 {
			return fmt.Errorf("%w: no JPEG XL codestream box before final %q box", jxl.ErrInvalid, kind)
		}
		if _, err := io.CopyN(io.Discard, r.input, payload); err != nil {
			return configUnexpectedEOF(err)
		}
	}
	return nil
}

func configUnexpectedEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}
