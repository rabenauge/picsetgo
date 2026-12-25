package fits

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/rabenauge/picsetgo"
	native "github.com/rabenauge/picsetgo/internal/fits"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// Encoder writes one uncompressed primary image.
type Encoder struct{}

// EncodeOptions selects FITS storage. Zero keeps native FITS or XISF samples or
// uses unsigned 16-bit integers. Keywords accepts observation text cards.
type EncodeOptions struct {
	Bitpix   int
	Keywords map[string][]string
}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}
func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	f := (Decoder{}).FormatInfo()
	f.Extensions = []string{".fits", ".fit", ".fts"}
	return picsetgo.ExportFormatInfo{FormatInfo: f, MaxBitDepth: 64}
}
func Encode(w io.Writer, src image.Image) error {
	img, ok := src.(*picsetgo.Image)
	if !ok {
		img = &picsetgo.Image{Image: src}
	}
	return picsetgo.Encode(w, img, "fits", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	var opts EncodeOptions
	if options != nil {
		o, ok := options.(*EncodeOptions)
		if !ok {
			return fmt.Errorf("%w: expected *fits.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
		}
		if o != nil {
			opts = *o
		}
	}
	b := img.Bounds()
	if err := imagelimit.Dimensions(b.Dx(), b.Dy()); err != nil {
		return err
	}
	channels := 3
	if m := img.ColorModel(); m == color.GrayModel || m == color.Gray16Model {
		channels = 1
	}
	src, _ := img.Image.(*Image)
	nativeBits := 0
	if raw, ok := img.Image.(sampleImage); ok {
		nativeBits = map[string]int{"UInt8": 8, "UInt16": 16, "UInt32": 32, "UInt64": 64, "Float32": -32, "Float64": -64}[raw.SampleFormat()]
		if raw.Channels() <= 2 {
			channels = 1
		}
	}
	bits := opts.Bitpix
	if bits == 0 {
		bits = 16
		if src != nil {
			bits = src.bitpix
		} else if nativeBits != 0 {
			bits = nativeBits
		}
	}
	switch bits {
	case 8, 16, 32, 64, -32, -64:
	default:
		return fmt.Errorf("%w: unsupported FITS BITPIX %d", picsetgo.ErrInvalidEncodeOptions, bits)
	}
	width := max(bits, -bits) / 8
	size, err := imagelimit.Bytes(b.Dx(), b.Dy(), channels, width)
	if err != nil {
		return err
	}
	var cards []byte
	add := func(key string, value any) {
		cards = fmt.Appendf(cards, "%-80s", fmt.Sprintf("%-8s= %20v", key, value))
	}
	add("SIMPLE", "T")
	add("BITPIX", bits)
	if channels == 1 {
		add("NAXIS", 2)
	} else {
		add("NAXIS", 3)
	}
	add("NAXIS1", b.Dx())
	add("NAXIS2", b.Dy())
	if channels == 3 {
		add("NAXIS3", 3)
		s, _ := native.TextCard("CTYPE3", "RGB")
		cards = append(cards, s...)
	}
	exact := src != nil && src.bitpix == bits
	if exact {
		if len(src.Pix) != size {
			return fmt.Errorf("FITS: invalid native buffer")
		}
		if src.scale != 1 {
			add("BSCALE", strconv.FormatFloat(src.scale, 'G', -1, 64))
		}
		if src.zero != 0 {
			add("BZERO", strconv.FormatFloat(src.zero, 'G', -1, 64))
		}
		if src.blank != nil {
			add("BLANK", *src.blank)
		}
	} else if bits > 8 {
		add("BZERO", uint64(1)<<(bits-1))
	}
	if obs, ok := img.Meta["fitsObservation"].(map[string][]string); ok {
		merged := make(map[string][]string, len(obs))
		maps.Copy(merged, obs)
		maps.Copy(merged, opts.Keywords)
		opts.Keywords = merged
	}
	for _, key := range slices.Sorted(maps.Keys(opts.Keywords)) {
		switch key {
		case "OBJECT", "AUTHOR", "COMMENT", "HISTORY", "INSTRUME", "TELESCOP", "OBSERVER", "FILTER", "DATE-OBS", "BUNIT", "ORIGIN":
		default:
			return fmt.Errorf("%w: unsupported FITS keyword %q", picsetgo.ErrInvalidEncodeOptions, key)
		}
		for _, value := range opts.Keywords[key] {
			s, err := native.TextCard(key, value)
			if err != nil {
				return err
			}
			if len(cards) >= 8<<20 {
				return imagelimit.ErrInputTooLarge
			}
			cards = append(cards, s...)
		}
	}
	header, err := native.FinishHeader(cards)
	if err != nil {
		return err
	}
	pad := (native.Block - size%native.Block) % native.Block
	if len(header)+size+pad > imagelimit.MaxBytes {
		return imagelimit.ErrInputTooLarge
	}
	if err = nativeexport.Write(w, header); err != nil {
		return err
	}
	if exact {
		err = nativeexport.Write(w, src.Pix)
	} else {
		err = writeSamples(w, img, b, bits, channels, width, bits == nativeBits)
	}
	if err != nil || pad == 0 {
		return err
	}
	return nativeexport.Write(w, make([]byte, pad))
}

// Read native XISF samples without requiring the XISF package in FITS-only builds.
type sampleImage interface {
	Channels() int
	SampleFormat() string
	RawSampleAt(x, y, channel int) (uint64, bool)
}

type physicalImage interface {
	PhysicalAt(x, y, channel int) (float64, bool)
}

func writeSamples(w io.Writer, img *picsetgo.Image, b image.Rectangle, bits, channels, width int, rawSamples bool) error {
	be := binary.BigEndian
	row := make([]byte, 0, min(65536, b.Dx()*width))
	raw, _ := img.Image.(sampleImage)
	physical, _ := img.Image.(physicalImage)
	for c := range channels {
		for y := b.Max.Y - 1; y >= b.Min.Y; y-- {
			for x := b.Min.X; x < b.Max.X; x++ {
				if rawSamples {
					v, ok := raw.RawSampleAt(x, y, c)
					if !ok {
						return fmt.Errorf("FITS: unavailable sample")
					}
					if bits > 8 {
						v ^= uint64(1) << (bits - 1)
					}
					var word [8]byte
					be.PutUint64(word[:], v)
					row = append(row, word[8-width:]...)
				} else {
					var v uint16
					var f float64
					if physical != nil && bits < 0 {
						var ok bool
						f, ok = physical.PhysicalAt(x, y, c)
						if !ok {
							f = math.NaN()
						}
					} else {
						p := color.NRGBA64Model.Convert(img.At(x, y)).(color.NRGBA64)
						v = [3]uint16{p.R, p.G, p.B}[c]
						f = float64(v) / 65535
					}
					switch bits {
					case 8:
						row = append(row, byte((uint32(v)+128)/257))
					case 16:
						row = be.AppendUint16(row, v^0x8000)
					case 32:
						row = be.AppendUint32(row, uint32(v)*0x10001^0x80000000)
					case 64:
						row = be.AppendUint64(row, uint64(v)*0x1000100010001^0x8000000000000000)
					case -32:
						row = be.AppendUint32(row, math.Float32bits(float32(f)))
					case -64:
						row = be.AppendUint64(row, math.Float64bits(f))
					}
				}
				if len(row) == cap(row) || x == b.Max.X-1 {
					if err := nativeexport.Write(w, row); err != nil {
						return err
					}
					row = row[:0]
				}
			}
		}
	}
	return nil
}
