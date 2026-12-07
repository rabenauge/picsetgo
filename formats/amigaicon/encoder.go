package amigaicon

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"reflect"

	"github.com/rabenauge/picsetgo"
)

// Encoder writes AmigaOS 4 ARGB project icons with classic fallback images.
type Encoder struct{}

// OS4EncodeOptions sets the optional selected state when exporting an icon.
// With nil format options an imported selected state is reused. Set Selected
// to nil in explicit options to export just the primary image.
type OS4EncodeOptions struct {
	Selected image.Image
}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: picsetgo.FormatInfo{
			Format: "amigaicon", Description: "AmigaOS 4 ARGB Workbench icon",
			Extensions: []string{".info"}, MimeTypes: []string{"image/x-amiga-icon"},
		},
		SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 8,
	}
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if w == nil || img == nil || img.Image == nil {
		return errors.New("AmigaOS 4 icon export requires a writer and image")
	}
	var selected image.Image
	switch opts := options.(type) {
	case nil:
		if meta, ok := img.Hardware.(IconMetadata); ok {
			selected = meta.Selected
		}
	case *OS4EncodeOptions:
		if opts != nil {
			selected = opts.Selected
		}
	default:
		return fmt.Errorf("%w: expected *amigaicon.OS4EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
	}
	size := img.Bounds().Size()
	if size.X < 1 || size.X > 256 || size.Y < 1 || size.Y > 256 {
		return errors.New("AmigaOS 4 icon width and height must be 1–256 pixels")
	}
	if selected != nil {
		value := reflect.ValueOf(selected)
		if (value.Kind() == reflect.Pointer && value.IsNil()) || selected.Bounds().Size() != size {
			return fmt.Errorf("%w: selected icon image must match normal dimensions", picsetgo.ErrInvalidEncodeOptions)
		}
	}

	diskObject := make([]byte, 78)
	binary.BigEndian.PutUint16(diskObject, diskObjectMagic)
	binary.BigEndian.PutUint16(diskObject[2:], diskObjectVersion)
	binary.BigEndian.PutUint16(diskObject[gadgetWidthOffset:], uint16(size.X))
	binary.BigEndian.PutUint16(diskObject[gadgetHeightOffset:], uint16(size.Y))
	flags := uint16(4) // GFLG_GADGIMAGE
	binary.BigEndian.PutUint32(diskObject[gadgetRenderOffset:], 0xffffffff)
	if selected != nil {
		flags |= 2 // Use the alternate selection image.
		binary.BigEndian.PutUint32(diskObject[gadgetSelectRenderOffset:], 0xffffffff)
	}
	binary.BigEndian.PutUint16(diskObject[16:], flags)
	binary.BigEndian.PutUint16(diskObject[18:], 1) // Release-verify activation
	binary.BigEndian.PutUint16(diskObject[20:], 1) // Boolean gadget
	diskObject[48] = 4                             // WBPROJECT
	binary.BigEndian.PutUint32(diskObject[58:], 0x80000000)
	binary.BigEndian.PutUint32(diskObject[62:], 0x80000000)
	binary.BigEndian.PutUint32(diskObject[74:], 4096)

	diskObject = appendClassicFallback(diskObject, img.Image)
	if selected != nil {
		diskObject = appendClassicFallback(diskObject, selected)
	}
	form := appendIconChunk([]byte("ICON"), "FACE", []byte{byte(size.X - 1), byte(size.Y - 1), 2, 0x11, 0, 1})
	for _, state := range []image.Image{img.Image, selected} {
		if state == nil {
			break
		}
		argb, err := encodeARGBImage(state)
		if err != nil {
			return err
		}
		form = appendIconChunk(form, "ARGB", argb)
	}
	data := appendIconChunk(diskObject, "FORM", form)
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

func encodeARGBImage(src image.Image) ([]byte, error) {
	bounds := src.Bounds()
	raw := make([]byte, 0, bounds.Dx()*bounds.Dy()*4)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			raw = append(raw, pixel.A, pixel.R, pixel.G, pixel.B)
		}
	}
	var buf bytes.Buffer
	buf.Write(make([]byte, argbHeaderSize))
	writer := zlib.NewWriter(&buf)
	if _, err := writer.Write(raw); err != nil {
		writer.Close()
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	chunk := buf.Bytes()
	binary.BigEndian.PutUint32(chunk, 1)
	binary.BigEndian.PutUint32(chunk[4:], uint32(len(chunk)-argbHeaderSize-1))
	return chunk, nil
}

func appendClassicFallback(dst []byte, src image.Image) []byte {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	rowBytes := (width + 15) / 16 * 2
	planeSize := rowBytes * height
	const imageHeaderSize = 20
	dst = append(dst, make([]byte, imageHeaderSize+2*planeSize)...)
	img := dst[len(dst)-imageHeaderSize-2*planeSize:]
	binary.BigEndian.PutUint16(img[4:], uint16(width))
	binary.BigEndian.PutUint16(img[6:], uint16(height))
	binary.BigEndian.PutUint16(img[8:], 2)
	binary.BigEndian.PutUint32(img[10:], 0xffffffff)
	img[14] = 3 // PlanePick for two stored planes.
	raster := img[imageHeaderSize:]
	for y := range height {
		for x := range width {
			pixel := color.NRGBAModel.Convert(src.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			if pixel.A < 128 {
				continue
			}
			off := y*rowBytes + x/8
			// Reserve index zero for the Workbench background. Use the black
			// and white indices for a recognizable low-color silhouette.
			if 299*int(pixel.R)+587*int(pixel.G)+114*int(pixel.B) >= 128000 {
				off += planeSize
			}
			raster[off] |= 0x80 >> uint(x%8)
		}
	}
	return dst
}

func appendIconChunk(dst []byte, tag string, payload []byte) []byte {
	dst = append(dst, tag...)
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(payload)))
	dst = append(dst, payload...)
	if len(payload)%2 != 0 {
		dst = append(dst, 0)
	}
	return dst
}
