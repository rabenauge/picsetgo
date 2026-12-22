// Package softimagepic decodes Softimage PIC pictures with 8- or 16-bit channels.
package softimagepic

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Magic identifies a Softimage PIC file.
const Magic = "\x53\x80\xf6\x34"

const (
	raw = iota
	pureRLE
	mixedRLE
)

// Decoder identifies and reads Softimage PIC pictures.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "softimagepic" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Softimage PIC picture",
		Extensions: []string{".pic"}, MimeTypes: []string{"image/x-pic"},
	}
}

func (d Decoder) Match(data []byte) bool        { return d.MatchSignature(data) }
func (Decoder) MatchSignature(data []byte) bool { return bytes.HasPrefix(data, []byte(Magic)) }

// Decode reads a Softimage PIC picture, preserving sample precision and alpha.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads the fixed header and its channel packet descriptions.
func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := readHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	var model color.Model = color.NRGBAModel
	if h.bpc == 2 {
		model = color.NRGBA64Model
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: model}, nil
}

type fileHeader struct {
	width, height, bpc int
	mask               byte
	packets            []packet
}

type packet struct {
	bpc, encoding int
	channels      []int // 0=R, 1=G, 2=B, 3=A, in file order
}

func readHeader(r io.Reader) (fileHeader, error) {
	var h fileHeader
	b, err := imagereader.Header(r, 104)
	if err != nil {
		return h, err
	}
	if !(Decoder{}).MatchSignature(b) || string(b[88:92]) != "PICT" {
		return h, errors.New("invalid Softimage PIC header")
	}
	h.width = int(binary.BigEndian.Uint16(b[92:94]))
	h.height = int(binary.BigEndian.Uint16(b[94:96]))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	for {
		var desc [4]byte
		if _, err := io.ReadFull(r, desc[:]); err != nil {
			return h, err
		}
		if desc[1] != 8 && desc[1] != 16 {
			return h, fmt.Errorf("softimagepic: unsupported sample depth %d", desc[1])
		}
		if desc[2] > mixedRLE {
			return h, fmt.Errorf("softimagepic: unsupported packet encoding %#x", desc[2])
		}
		mask := desc[3]
		if mask == 0 || mask&0xf != 0 {
			return h, fmt.Errorf("softimagepic: invalid channel mask %#x", mask)
		}
		p := packet{bpc: int(desc[1]) / 8, encoding: int(desc[2])}
		for ch := range 4 {
			if mask&(0x80>>ch) != 0 {
				p.channels = append(p.channels, ch)
			}
		}
		h.mask |= mask
		h.bpc = max(h.bpc, p.bpc)
		h.packets = append(h.packets, p)
		if desc[0] == 0 {
			break
		}
		if len(h.packets) >= 4 {
			return h, errors.New("softimagepic: too many channel packets")
		}
	}
	_, err = imagelimit.Bytes(h.width, h.height, 4, h.bpc)
	return h, err
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	r := bytes.NewReader(data)
	h, err := readHeader(r)
	if err != nil {
		return nil, err
	}
	payload := data[len(data)-r.Len():]
	// Check the compressed raster before allocating the expanded image. This pass
	// skips each run's payload without visiting the individual output pixels.
	if err := h.scanlines(payload, nil); err != nil {
		return nil, err
	}
	bounds := image.Rect(0, 0, h.width, h.height)
	var img image.Image
	var pix []byte
	if h.bpc == 1 {
		dst := image.NewNRGBA(bounds)
		img, pix = dst, dst.Pix
	} else {
		dst := image.NewNRGBA64(bounds)
		img, pix = dst, dst.Pix
	}
	if h.mask&0x10 == 0 {
		for i := 3 * h.bpc; i < len(pix); i += 4 * h.bpc {
			for j := range h.bpc {
				pix[i+j] = 255
			}
		}
	}
	if err := h.scanlines(payload, pix); err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: map[string]any{
		"width": h.width, "height": h.height, "channels": bits.OnesCount8(h.mask), "bitsPerChannel": h.bpc * 8,
	}}, nil
}

func (h *fileHeader) scanlines(src, dst []byte) error {
	for y := range h.height {
		var row []byte
		if dst != nil {
			stride := h.width * 4 * h.bpc
			row = dst[y*stride : (y+1)*stride]
		}
		for _, p := range h.packets {
			var err error
			src, err = p.row(src, row, h.width, h.bpc)
			if err != nil {
				return fmt.Errorf("softimagepic: row %d: %w", y, err)
			}
		}
	}
	return nil
}

func (p packet) row(src, dst []byte, width, outBPC int) ([]byte, error) {
	sampleSize := p.bpc * len(p.channels)
	for x := 0; x < width; {
		count := width - x
		repeat := false
		if p.encoding != raw {
			if len(src) == 0 {
				return nil, io.ErrUnexpectedEOF
			}
			control := int(src[0])
			src = src[1:]
			switch {
			case p.encoding == pureRLE:
				count, repeat = control, true
			case control < 128:
				count = control + 1
			case control == 128:
				if len(src) < 2 {
					return nil, io.ErrUnexpectedEOF
				}
				count, repeat = int(binary.BigEndian.Uint16(src)), true
				src = src[2:]
			default:
				count, repeat = control-127, true
			}
		}
		if count < 1 || count > width-x {
			return nil, errors.New("invalid scanline run length")
		}
		encodedSize := count * sampleSize
		if repeat {
			encodedSize = sampleSize
		}
		if len(src) < encodedSize {
			return nil, io.ErrUnexpectedEOF
		}
		if dst != nil {
			p.writeRun(dst[x*4*outBPC:(x+count)*4*outBPC], src[:encodedSize], outBPC, repeat)
		}
		src = src[encodedSize:]
		x += count
	}
	return src, nil
}

// writeRun updates only the channels in this packet. Other packets on the same
// row can supply the remaining channels or overwrite an earlier channel.
func (p packet) writeRun(dst, src []byte, outBPC int, repeat bool) {
	step := len(p.channels) * p.bpc
	if len(p.channels) == 4 && p.bpc == outBPC {
		n := copy(dst, src)
		for n < len(dst) {
			n += copy(dst[n:], dst[:n])
		}
		return
	}
	if repeat {
		step = 0
	}
	for i, ch := range p.channels {
		s := i * p.bpc
		if outBPC == 1 {
			for j := ch; j < len(dst); j += 4 {
				dst[j] = src[s]
				s += step
			}
		} else {
			// Replicate an 8-bit channel, or retain both bytes of a 16-bit channel.
			for j := ch * 2; j < len(dst); j += 8 {
				dst[j], dst[j+1] = src[s], src[s+p.bpc-1]
				s += step
			}
		}
	}
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
