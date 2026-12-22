// Package amigaicon reads Amiga Workbench .info files and writes AmigaOS 4 ARGB icons.
package amigaicon

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	diskObjectMagic   = 0xE310
	diskObjectVersion = 1

	gadgetWidthOffset        = 12
	gadgetHeightOffset       = 14
	gadgetRenderOffset       = 22
	gadgetSelectRenderOffset = 26
)

// Decoder reads DiskObject and PNG Workbench icons. It prefers ARGB, GlowIcon
// and NewIcon states, in that order, before falling back to classic imagery.
// The normal state is returned; selected states are alternatives, not animation.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "amigaicon" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "amigaicon",
		Description: "Amiga Workbench .info icon (classic, NewIcon, GlowIcon, OS4 ARGB and PNG)",
		Extensions:  []string{".info"},
		MimeTypes:   []string{"image/x-amiga-icon"},
	}
}

func isDiskObject(data []byte) bool {
	return len(data) >= 80 && binary.BigEndian.Uint16(data[0:2]) == diskObjectMagic
}

func (Decoder) Match(data []byte) bool {
	return isDiskObject(data) || matchesPNGIcon(data)
}

func (Decoder) MatchSignature(data []byte) bool {
	if isDiskObject(data) {
		return binary.BigEndian.Uint16(data[2:4]) == diskObjectVersion
	}
	return matchesPNGIcon(data)
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if isPNG(data) {
		return decodePNGIconLimited(data, limits)
	}
	if !isDiskObject(data) {
		return nil, errors.New("not an Amiga .info icon")
	}
	version := binary.BigEndian.Uint16(data[2:4])
	if version != diskObjectVersion {
		return nil, fmt.Errorf("unsupported DiskObject version %d", version)
	}
	var warnings []string
	tail, tailErr := readIconTail(data)
	if tailErr == nil {
		colored, recognized, notes, err := colorExtensions(data, tail, limits)
		if err != nil {
			return nil, err
		}
		if colored != nil {
			return colored, nil
		}
		warnings = notes
		if recognized {
			data = data[:tail.imageEnd]
		}
	} else if tail.imageEnd > 0 && (binary.BigEndian.Uint32(data[50:54]) != 0 || binary.BigEndian.Uint32(data[54:58]) != 0 || binary.BigEndian.Uint32(data[70:74]) != 0) {
		warnings = append(warnings, fmt.Sprintf("Amiga icon extension data ignored: %v", tailErr))
		data = data[:tail.imageEnd]
	}

	// The Gadget stores two Image pointer fields: GadgetRender and SelectRender.
	// On disk these are often original memory addresses rather than file offsets;
	// some test/hand-built files use offsets. We handle offset-like values first,
	// then fall back to scanning the serialized DiskObject tail.
	// Subtract sizes before comparing offsets to avoid 32-bit int overflow.
	candidates := []int{}
	for _, off := range []int{gadgetRenderOffset, gadgetSelectRenderOffset} {
		p := int(binary.BigEndian.Uint32(data[off : off+4]))
		if p > 0 && p <= len(data)-20 {
			candidates = append(candidates, p)
		}
	}

	var best *decodedIconImage
	for _, off := range candidates {
		if off < 0 {
			continue
		}
		di, err := decodeImageAt(data, off, limits)
		if errors.Is(err, picsetgo.ErrDecodeLimit) {
			return nil, err
		}
		if err == nil {
			best = di
			break
		}
	}
	if best == nil {
		// An in-file pointer can still address unrelated serialized data.
		// Scan the tail whenever neither candidate yields a valid image.
		if off := findFirstImage(data, 78); off >= 0 {
			var err error
			best, err = decodeImageAt(data, off, limits)
			if err != nil {
				return nil, err
			}
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no supported classic icon Image found; extension diagnostics: %v", warnings)
	}

	gadgetW := int(binary.BigEndian.Uint16(data[gadgetWidthOffset : gadgetWidthOffset+2]))
	gadgetH := int(binary.BigEndian.Uint16(data[gadgetHeightOffset : gadgetHeightOffset+2]))
	out, err := renderOnGadgetCanvas(best, gadgetW, gadgetH, limits)
	if err != nil {
		return nil, err
	}
	b := out.Bounds()
	meta := map[string]any{
		"width":       b.Dx(),
		"height":      b.Dy(),
		"depth":       best.depth,
		"type":        data[48],
		"variant":     "classic",
		"imageOffset": best.offset,
	}
	if best.nextOffset > 0 {
		meta["selectImageOffset"] = best.nextOffset
	}

	return &picsetgo.Image{Image: out, Format: d.Format(), Meta: meta, Warnings: warnings}, nil
}

func renderOnGadgetCanvas(img *decodedIconImage, gadgetW, gadgetH int, limits picsetgo.DecodeLimits) (image.Image, error) {
	iconRect := image.Rect(img.x, img.y, img.x+img.w, img.y+img.h)
	canvasRect := iconRect
	if gadgetW > 0 && gadgetH > 0 {
		canvasRect = canvasRect.Union(image.Rect(0, 0, gadgetW, gadgetH))
	}
	// Offsets and gadget dimensions can make the canvas much larger than
	// the bounded icon bitmap. Validate the final union before allocating it.
	if err := imagelimit.Dimensions(canvasRect.Dx(), canvasRect.Dy()); err != nil {
		return nil, fmt.Errorf("invalid icon canvas: %w", err)
	}
	if err := limits.CheckRaster(canvasRect.Dx(), canvasRect.Dy(), 4); err != nil {
		return nil, err
	}
	if canvasRect.Min.X == 0 && canvasRect.Min.Y == 0 &&
		canvasRect.Dx() == img.w && canvasRect.Dy() == img.h {
		return img.img, nil
	}

	out := image.NewRGBA(image.Rect(0, 0, canvasRect.Dx(), canvasRect.Dy()))
	draw.Draw(out, out.Bounds(), image.NewUniform(classicColors[0]), image.Point{}, draw.Src)
	draw.Draw(out, iconRect.Sub(canvasRect.Min), img.img, img.img.Bounds().Min, draw.Src)
	return out, nil
}

type decodedIconImage struct {
	img        image.Image
	x, y       int
	w, h       int
	depth      int
	offset     int
	nextOffset int
}

func findFirstImage(data []byte, start int) int {
	for off := start; off <= len(data)-20; off += 2 {
		if plausibleImage(data, off) {
			return off
		}
	}
	return -1
}

func plausibleImage(data []byte, off int) bool {
	w := int(binary.BigEndian.Uint16(data[off+4 : off+6]))
	h := int(binary.BigEndian.Uint16(data[off+6 : off+8]))
	depth := int(binary.BigEndian.Uint16(data[off+8 : off+10]))
	if w <= 0 || w > 512 || h <= 0 || h > 512 || depth <= 0 || depth > 8 {
		return false
	}
	if bits.OnesCount8(data[off+14]) > depth {
		return false
	}
	rowsWords := (w + 15) / 16
	need := rowsWords * 2 * h * depth
	dataPtr := int(binary.BigEndian.Uint32(data[off+10 : off+14]))
	if dataPtr > 0 && dataPtr <= len(data)-need {
		return true
	}
	return off+20 <= len(data)-need
}

func decodeImageAt(data []byte, off int, limits picsetgo.DecodeLimits) (*decodedIconImage, error) {
	if off < 0 || off > len(data)-20 || !plausibleImage(data, off) {
		return nil, errors.New("invalid Image structure")
	}
	x := int(int16(binary.BigEndian.Uint16(data[off : off+2])))
	y := int(int16(binary.BigEndian.Uint16(data[off+2 : off+4])))
	w := int(binary.BigEndian.Uint16(data[off+4 : off+6]))
	h := int(binary.BigEndian.Uint16(data[off+6 : off+8]))
	depth := int(binary.BigEndian.Uint16(data[off+8 : off+10]))
	imageDataPtr := int(binary.BigEndian.Uint32(data[off+10 : off+14]))
	planePick := data[off+14]
	planeOnOff := data[off+15]
	next := int(binary.BigEndian.Uint32(data[off+16 : off+20]))

	rowsWords := (w + 15) / 16
	rowBytes := rowsWords * 2
	need := rowBytes * h * depth
	dataOff := off + 20
	if imageDataPtr > 0 && imageDataPtr <= len(data)-need {
		dataOff = imageDataPtr
	}
	if dataOff > len(data)-need {
		return nil, errors.New("truncated icon image data")
	}

	if err := limits.CheckRaster(w, h, 4); err != nil {
		return nil, err
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	src := data[dataOff : dataOff+need]

	// Each stored plane drives the next set bit of PlanePick. Unpicked
	// bits come from PlaneOnOff, independently of the bitmap.
	base := uint64(planeOnOff&^planePick) * 0x0101010101010101
	for y := range h {
		dst := out.Pix[y*out.Stride:][:w*4]
		for column := 0; len(dst) > 0; column++ {
			indices := base
			offset := y*rowBytes + column
			for pick := planePick; pick != 0; pick &= pick - 1 {
				indices |= bitplane.Expand(src[offset]) * uint64(pick&-pick)
				offset += rowBytes * h
			}
			for range min(8, len(dst)/4) {
				c := classicColors[indices&7]
				dst[0], dst[1], dst[2], dst[3] = c.R, c.G, c.B, c.A
				dst = dst[4:]
				indices >>= 8
			}
		}
	}
	return &decodedIconImage{img: out, x: x, y: y, w: w, h: h, depth: depth, offset: off, nextOffset: next}, nil
}

// Classic Workbench-ish defaults. Real icon screen colors are user-configurable;
// old .info files generally store indexes, not a private palette.
var classicColors = [...]color.RGBA{
	{0x95, 0x95, 0x95, 0xff}, // grey background
	{0x00, 0x00, 0x00, 0xff}, // black
	{0xff, 0xff, 0xff, 0xff}, // white
	{0x3b, 0x67, 0xa2, 0xff}, // blue
	{0xff, 0x88, 0x00, 0xff},
	{0x00, 0xaa, 0x66, 0xff},
	{0xaa, 0x33, 0x88, 0xff},
	{0xff, 0xdd, 0x55, 0xff},
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }
