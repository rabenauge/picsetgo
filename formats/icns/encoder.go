package icns

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"golang.org/x/image/draw"
)

// Encoder writes a macOS icon family from a single source image.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: (Decoder{}).FormatInfo(), SupportsTransparency: true,
		SupportsPartialAlpha: true, MaxBitDepth: 8,
	}
}

// Encode writes all standard macOS icon sizes, including the Retina variants.
// Each rendition fits the source to a square with transparent padding.
func Encode(w io.Writer, img image.Image) error {
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, magic, nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: ICNS does not use format options", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("ICNS requires a writer and image")
	}
	bounds := img.Bounds()
	if err := imagelimit.Dimensions(bounds.Dx(), bounds.Dy()); err != nil {
		return err
	}

	var output bytes.Buffer
	output.WriteString("icns\x00\x00\x00\x00")
	pngs := make(map[int][]byte)
	for _, slot := range iconSlots {
		var payload []byte
		if slot.argb {
			payload = encodeARGB(renderIcon(img.Image, bounds, slot.size))
		} else {
			payload = pngs[slot.size]
			if payload == nil {
				var buffer bytes.Buffer
				if err := png.Encode(&buffer, renderIcon(img.Image, bounds, slot.size)); err != nil {
					return fmt.Errorf("encode %s rendition: %w", slot.kind, err)
				}
				payload = buffer.Bytes()
				pngs[slot.size] = payload
			}
		}
		output.WriteString(slot.kind)
		var length [4]byte
		binary.BigEndian.PutUint32(length[:], uint32(headerSize+len(payload)))
		output.Write(length[:])
		output.Write(payload)
	}
	data := output.Bytes()
	binary.BigEndian.PutUint32(data[4:8], uint32(len(data)))
	return nativeexport.Write(w, data)
}

// The smallest 1x slots use the ARGB encoding emitted by Apple's iconutil.
// The remaining slots contain PNG, including the 32- and 64-pixel 2x variants.
var iconSlots = [...]struct {
	kind string
	size int
	argb bool
}{
	{"ic04", 16, true}, {"ic05", 32, true}, {"ic07", 128, false}, {"ic08", 256, false},
	{"ic09", 512, false}, {"ic10", 1024, false}, {"ic11", 32, false}, {"ic12", 64, false},
	{"ic13", 256, false}, {"ic14", 512, false},
}

func renderIcon(src image.Image, bounds image.Rectangle, side int) *image.NRGBA {
	width, height := int64(bounds.Dx()), int64(bounds.Dy())
	longest := max(width, height)
	x := max(1, int((int64(side)*width+longest/2)/longest))
	y := max(1, int((int64(side)*height+longest/2)/longest))
	offset := image.Pt((side-x)/2, (side-y)/2)
	area := image.Rectangle{Min: offset, Max: offset.Add(image.Pt(x, y))}
	pixels := image.NewNRGBA(image.Rect(0, 0, side, side))
	if x == bounds.Dx() && y == bounds.Dy() {
		draw.Draw(pixels, area, src, bounds.Min, draw.Src)
	} else {
		draw.ApproxBiLinear.Scale(pixels, area, src, bounds, draw.Src, nil)
	}
	return pixels
}

func encodeARGB(img *image.NRGBA) []byte {
	result := []byte("ARGB")
	plane := make([]byte, len(img.Pix)/4)
	for _, channel := range []int{3, 0, 1, 2} {
		for i := range plane {
			plane[i] = img.Pix[i*4+channel]
		}
		result = packPlane(result, plane)
	}
	// Allow macOS readers to consume the final blue sample before end of data.
	return append(result, 0)
}
