package radiance

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	radianceMagic = "#?RADIANCE"
	rgbeMagic     = "#?RGBE"
	autopanoMagic = "#?AUTOPANO"
	rgbeFormat    = "32-bit_rle_rgbe"
	xyzeFormat    = "32-bit_rle_xyze"
	maxHeaderSize = 1 << 20
)

type axis struct {
	tag    string
	length int
}

type header struct {
	encoding              string
	major, minor          axis
	width, height, raster int
	exposure, pixelAspect float64
	correction            [3]float64
	primaries             chromaticities
	hasPrimaries          bool
	rgbToXYZ              matrix
}

func defaultHeader(encoding string) header {
	return header{
		encoding: encoding, exposure: 1, pixelAspect: 1,
		correction: [3]float64{1, 1, 1}, primaries: radiancePrimaries, rgbToXYZ: radianceToXYZ,
	}
}

func pictureMagic(line string) bool {
	return line == radianceMagic || line == rgbeMagic || line == autopanoMagic
}

func pictureEncoding(line string) bool {
	return line == rgbeFormat || line == xyzeFormat
}

// Radiance also uses its magic for non-image files. Check the format field
// before claiming a match. Older pictures can omit it.
func matchPicture(data []byte) bool {
	if !bytes.HasPrefix(data, []byte("#?")) {
		return false
	}
	data = data[:min(len(data), maxHeaderSize)]
	line, data, ok := bytes.Cut(data, []byte{'\n'})
	if !ok || !pictureMagic(string(bytes.TrimSuffix(line, []byte{'\r'}))) {
		return false
	}
	for len(data) > 0 {
		line, data, ok = bytes.Cut(data, []byte{'\n'})
		value := bytes.TrimSpace(line)
		if encoding, found := bytes.CutPrefix(value, []byte("FORMAT=")); found {
			return pictureEncoding(string(bytes.TrimSpace(encoding)))
		}
		if ok && len(value) == 0 {
			resolution, _, _ := bytes.Cut(data, []byte{'\n'})
			return new(header).readResolution(string(resolution)) == nil
		}
	}
	return false
}

func readHeader(r io.Reader) (header, error) {
	if r == nil {
		return header{}, errors.New("radiance: nil reader")
	}
	input := bufio.NewReader(io.LimitReader(r, maxHeaderSize))
	h := defaultHeader(rgbeFormat)
	readLine := func() (string, error) {
		s, err := input.ReadString('\n')
		h.raster += len(s)
		if err != nil {
			if h.raster == maxHeaderSize {
				return "", errors.New("radiance: header exceeds size limit")
			}
			return "", fmt.Errorf("radiance: read header: %w", err)
		}
		return strings.TrimSpace(s), nil
	}
	line, err := readLine()
	if err != nil {
		return header{}, err
	}
	if !pictureMagic(line) {
		return header{}, errors.New("radiance: invalid picture identifier")
	}
	hasFormat := false
	for {
		line, err := readLine()
		if err != nil {
			return header{}, err
		}
		if line == "" {
			break
		}
		key, value, _ := strings.Cut(line, "=")
		value = strings.TrimSpace(value)
		switch key {
		case "FORMAT":
			if hasFormat || !pictureEncoding(value) {
				return header{}, fmt.Errorf("radiance: unexpected picture format %q", value)
			}
			h.encoding, hasFormat = value, true
		case "EXPOSURE":
			if err := multiplyHeaderValue(&h.exposure, value); err != nil {
				return header{}, fmt.Errorf("radiance: EXPOSURE: %w", err)
			}
		case "PIXASPECT":
			if err := multiplyHeaderValue(&h.pixelAspect, value); err != nil {
				return header{}, fmt.Errorf("radiance: PIXASPECT: %w", err)
			}
		case "COLORCORR":
			fields := strings.Fields(value)
			if len(fields) != len(h.correction) {
				return header{}, errors.New("radiance: COLORCORR needs three values")
			}
			for i, field := range fields {
				if err := multiplyHeaderValue(&h.correction[i], field); err != nil {
					return header{}, fmt.Errorf("radiance: COLORCORR: %w", err)
				}
			}
		case "PRIMARIES":
			fields := strings.Fields(value)
			if len(fields) != len(h.primaries) {
				return header{}, errors.New("radiance: PRIMARIES needs eight values")
			}
			for i, field := range fields {
				v, err := strconv.ParseFloat(field, 64)
				if err != nil || !finite(v) {
					return header{}, errors.New("radiance: invalid PRIMARIES value")
				}
				h.primaries[i] = v
			}
			// Some ImageMagick versions write zeros for unspecified primaries.
			if h.primaries == (chromaticities{}) {
				h.primaries, h.rgbToXYZ, h.hasPrimaries = radiancePrimaries, radianceToXYZ, false
				continue
			}
			h.rgbToXYZ, err = h.primaries.rgbToXYZ()
			if err != nil {
				return header{}, err
			}
			h.hasPrimaries = true
		}
	}
	line, err = readLine()
	if err != nil {
		return header{}, err
	}
	if err := h.readResolution(line); err != nil {
		return header{}, err
	}
	return h, nil
}

func multiplyHeaderValue(total *float64, value string) error {
	v, err := strconv.ParseFloat(value, 64)
	product := *total * v
	if err != nil || product <= 0 || !finite(product) {
		return errors.New("expected a positive finite factor")
	}
	*total = product
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (h *header) readResolution(line string) error {
	fields := strings.Fields(line)
	if len(fields) != 4 {
		return errors.New("radiance: invalid resolution")
	}
	for i, a := range []*axis{&h.major, &h.minor} {
		tag := fields[2*i]
		switch tag {
		case "+X", "-X", "+Y", "-Y":
		default:
			return errors.New("radiance: invalid resolution axis")
		}
		n, err := strconv.Atoi(fields[2*i+1])
		if err != nil || n <= 0 {
			return errors.New("radiance: invalid resolution dimension")
		}
		*a = axis{tag: tag, length: n}
	}
	if h.major.tag[1] == h.minor.tag[1] {
		return errors.New("radiance: repeated resolution axis")
	}
	h.width, h.height = h.minor.length, h.major.length
	if h.major.tag[1] == 'X' {
		h.width, h.height = h.height, h.width
	}
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return fmt.Errorf("radiance: %w", err)
	}
	return nil
}

func (h header) rasterOrder() (start, rowStep, pixelStep int) {
	step := func(a axis) int {
		stride := 1
		if a.tag[1] == 'Y' {
			stride = h.width
		}
		if a.tag == "-X" || a.tag == "+Y" {
			start += (a.length - 1) * stride
			return -stride
		}
		return stride
	}
	rowStep, pixelStep = step(h.major), step(h.minor)
	return
}
