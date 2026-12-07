package jpegxr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const (
	containerMagic = "II\xbc"
	fileHeaderSize = 8
	ifdEntrySize   = 12

	tagPixelFormat = 0xbc01
	tagOrientation = 0xbc02
	tagWidth       = 0xbc80
	tagHeight      = 0xbc81
	tagImageOffset = 0xbcc0
	tagImageLength = 0xbcc1
	tagAlphaOffset = 0xbcc2
	tagAlphaLength = 0xbcc3
	tagImageBands  = 0xbcc4
	tagAlphaBands  = 0xbcc5
)

// ErrUnsupported indicates a JPEG XR format or coding mode this decoder does not support.
var ErrUnsupported = errors.New("unsupported JPEG XR feature")

func matchContainer(data []byte) bool {
	return len(data) >= 4 && string(data[:3]) == containerMagic && data[3] <= 1
}

type pixelFormat struct {
	name          string
	depth         int // T.832 Table 23 OUTPUT_BITDEPTH code.
	gray          bool
	cmyk          bool
	alpha         bool
	premultiplied bool
	preserveAlpha bool // Allocate an alpha channel for a separate plane to fill.
}

func lookupPixelFormat(guid [16]byte) (pixelFormat, error) {
	// T.832 Table A.6 uses the WIC GUID byte order as stored in the file.
	const wicPrefix = "\x24\xc3\xdd\x6f\x03\x4e\xfe\x4b\xb1\x85\x3d\x77\x76\x8d\xc9"
	if string(guid[:15]) == wicPrefix {
		switch guid[15] {
		case 0x05:
			return pixelFormat{name: "BlackWhite", depth: depth1White, gray: true}, nil
		case 0x08:
			return pixelFormat{name: "8bppGray", depth: depth8, gray: true}, nil
		case 0x0b:
			return pixelFormat{name: "16bppGray", depth: depth16, gray: true}, nil
		case 0x0c:
			return pixelFormat{name: "24bppBGR", depth: depth8}, nil
		case 0x0d:
			return pixelFormat{name: "24bppRGB", depth: depth8}, nil
		case 0x0e:
			return pixelFormat{name: "32bppBGR", depth: depth8}, nil
		case 0x0f:
			return pixelFormat{name: "32bppBGRA", depth: depth8, alpha: true}, nil
		case 0x10:
			return pixelFormat{name: "32bppPBGRA", depth: depth8, alpha: true, premultiplied: true}, nil
		case 0x11:
			return pixelFormat{name: "32bppGrayFloat", depth: depth32F, gray: true}, nil
		case 0x15:
			return pixelFormat{name: "48bppRGB", depth: depth16}, nil
		case 0x16:
			return pixelFormat{name: "64bppRGBA", depth: depth16, alpha: true}, nil
		case 0x17:
			return pixelFormat{name: "64bppPRGBA", depth: depth16, alpha: true, premultiplied: true}, nil
		case 0x19:
			return pixelFormat{name: "128bppRGBAFloat", depth: depth32F, alpha: true}, nil
		case 0x1a:
			return pixelFormat{name: "128bppPRGBAFloat", depth: depth32F, alpha: true, premultiplied: true}, nil
		case 0x1b:
			return pixelFormat{name: "128bppRGBFloat", depth: depth32F}, nil
		case 0x1c:
			return pixelFormat{name: "32bppCMYK", depth: depth8, cmyk: true}, nil
		case 0x3a:
			return pixelFormat{name: "64bppRGBAHalf", depth: depth16F, alpha: true}, nil
		case 0x3b:
			return pixelFormat{name: "48bppRGBHalf", depth: depth16F}, nil
		case 0x3e:
			return pixelFormat{name: "16bppGrayHalf", depth: depth16F, gray: true}, nil
		case 0x42:
			return pixelFormat{name: "64bppRGBHalf", depth: depth16F}, nil
		}
	}
	// The Windows Imaging Component also defines these non-sequential GUIDs.
	switch string(guid[:]) {
	case "\x95\x6b\x8c\xd9\xfe\x3e\xd6\x47\xbb\x25\xeb\x17\x48\xab\x0c\xf1":
		return pixelFormat{name: "32bppRGB", depth: depth8}, nil
	case "\x2d\xad\xc7\xf5\x8d\x6a\xdd\x43\xa7\xa8\xa2\x99\x35\x26\x1a\xe9":
		return pixelFormat{name: "32bppRGBA", depth: depth8, alpha: true}, nil
	case "\x50\xa6\xc4\x3c\x27\xa5\x37\x4d\xa9\x16\x31\x42\xc7\xeb\xed\xba":
		return pixelFormat{name: "32bppPRGBA", depth: depth8, alpha: true, premultiplied: true}, nil
	case "\x8f\xd7\xfe\xe3\xdb\xe8\xcf\x4a\x84\xc1\xe9\x7f\x61\x36\xb3\x27":
		return pixelFormat{name: "96bppRGBFloat", depth: depth32F}, nil
	default:
		return pixelFormat{}, fmt.Errorf("%w: pixel format GUID %x", ErrUnsupported, guid)
	}
}

func (p pixelFormat) colorModel() color.Model {
	if p.floatingPoint() {
		return color.NRGBA64Model
	}
	if p.depth == depth16 {
		switch {
		case p.gray:
			return color.Gray16Model
		case p.premultiplied:
			return color.RGBA64Model
		default:
			return color.NRGBA64Model
		}
	}
	switch {
	case p.gray:
		return color.GrayModel
	case p.cmyk:
		return color.CMYKModel
	case p.premultiplied:
		return color.RGBAModel
	default:
		return color.NRGBAModel
	}
}

func (p pixelFormat) floatingPoint() bool {
	return p.depth == depth16F || p.depth == depth32F
}

func (p pixelFormat) bitDepth() int {
	switch p.depth {
	case depth1White, depth1Black:
		return 1
	case depth16, depth16F:
		return 16
	case depth32F:
		return 32
	default:
		return 8
	}
}

func (p pixelFormat) sampleBytes() int {
	if p.floatingPoint() {
		return 4 // FloatImage stores both source precisions as float32.
	}
	return max(1, p.bitDepth()/8)
}

func (p pixelFormat) matchesDepth(depth int) bool {
	return p.depth == depth || p.depth == depth1White && depth == depth1Black
}

func (p pixelFormat) outputColor() int {
	switch {
	case p.gray:
		return yOnly
	case p.cmyk:
		return outputCMYK
	default:
		return outputRGB
	}
}

func (p pixelFormat) imageChannels() int {
	if p.gray {
		return 1
	}
	if p.floatingPoint() && !p.alpha && !p.preserveAlpha {
		return 3
	}
	return 4
}

type byteSpan struct{ start, end int64 }

func (a byteSpan) overlaps(b byteSpan) bool {
	return a.start < b.end && b.start < a.end
}

type container struct {
	version     byte
	width       int
	height      int
	orientation int
	format      pixelFormat
	primary     byteSpan
	alpha       byteSpan
	imageBands  int // -1 when the IFD did not declare band presence.
	alphaBands  int
}

func (c container) config() image.Config {
	width, height := c.width, c.height
	if c.orientation >= 4 {
		width, height = height, width
	}
	return image.Config{ColorModel: c.format.colorModel(), Width: width, Height: height}
}

func readIFD(source io.ReaderAt, offset, limit int64) (map[uint16]uint32, byteSpan, error) {
	if offset&1 != 0 || offset < fileHeaderSize || offset+2 > limit {
		return nil, byteSpan{}, errors.New("invalid JPEG XR IFD offset")
	}
	var countBytes [2]byte
	if _, err := source.ReadAt(countBytes[:], offset); err != nil {
		return nil, byteSpan{}, fmt.Errorf("JPEG XR IFD entry count: %w", err)
	}
	count := int(binary.LittleEndian.Uint16(countBytes[:]))
	if count == 0 {
		return nil, byteSpan{}, errors.New("empty JPEG XR IFD")
	}
	size := count*ifdEntrySize + 4
	span := byteSpan{offset, offset + 2 + int64(size)}
	if span.end > limit {
		return nil, byteSpan{}, errors.New("JPEG XR IFD extends beyond the input")
	}
	entries := make([]byte, size)
	if _, err := source.ReadAt(entries, offset+2); err != nil {
		return nil, byteSpan{}, fmt.Errorf("JPEG XR IFD entries: %w", err)
	}
	next := int64(binary.LittleEndian.Uint32(entries[count*ifdEntrySize:]))
	if next != 0 && (next < fileHeaderSize || next&1 != 0 || next+2 > limit || span.overlaps(byteSpan{next, next + 2})) {
		return nil, byteSpan{}, errors.New("invalid JPEG XR next IFD offset")
	}
	values := make(map[uint16]uint32)
	for i := 0; i < count; i++ {
		entry := entries[i*ifdEntrySize:][:ifdEntrySize]
		tag := binary.LittleEndian.Uint16(entry)
		kind := binary.LittleEndian.Uint16(entry[2:])
		length := binary.LittleEndian.Uint32(entry[4:])
		var value uint32
		switch tag {
		case tagPixelFormat:
			if kind != 1 || length != 16 {
				return nil, byteSpan{}, errors.New("invalid JPEG XR pixel format tag")
			}
			value = binary.LittleEndian.Uint32(entry[8:])
		case tagOrientation, tagWidth, tagHeight, tagImageOffset, tagImageLength, tagAlphaOffset, tagAlphaLength, tagImageBands, tagAlphaBands:
			if length != 1 {
				return nil, byteSpan{}, fmt.Errorf("invalid JPEG XR IFD element count for tag %#04x", tag)
			}
			switch kind {
			case 1:
				value = uint32(entry[8])
			case 3:
				value = uint32(binary.LittleEndian.Uint16(entry[8:]))
			case 4:
				value = binary.LittleEndian.Uint32(entry[8:])
			default:
				return nil, byteSpan{}, fmt.Errorf("invalid JPEG XR IFD element type for tag %#04x", tag)
			}
		default:
			// Annex A allows private tags and entries added by later revisions.
			continue
		}
		if _, duplicate := values[tag]; duplicate {
			return nil, byteSpan{}, fmt.Errorf("duplicate JPEG XR IFD tag %#04x", tag)
		}
		values[tag] = value
	}
	for _, tag := range []uint16{tagPixelFormat, tagWidth, tagHeight, tagImageOffset, tagImageLength} {
		if _, ok := values[tag]; !ok {
			return nil, byteSpan{}, fmt.Errorf("missing JPEG XR IFD tag %#04x", tag)
		}
	}
	return values, span, nil
}

// readContainer parses the first Annex A IFD. A negative size means that only
// the header is available, so stream positions are checked against the input cap.
func readContainer(source io.ReaderAt, size int64) (container, error) {
	var c container
	if size > imagelimit.MaxBytes {
		return c, imagelimit.ErrInputTooLarge
	}
	var h [fileHeaderSize]byte
	if _, err := source.ReadAt(h[:], 0); err != nil {
		return c, fmt.Errorf("JPEG XR file header: %w", err)
	}
	if string(h[:3]) != containerMagic {
		return c, errors.New("invalid JPEG XR signature")
	}
	if h[3] > 1 {
		return c, fmt.Errorf("%w: file version %d", ErrUnsupported, h[3])
	}
	c.version = h[3]
	limit := size
	if limit < 0 {
		limit = imagelimit.MaxBytes
	}
	values, ifd, err := readIFD(source, int64(binary.LittleEndian.Uint32(h[4:])), limit)
	if err != nil {
		return c, err
	}
	width, height := values[tagWidth], values[tagHeight]
	if width > imagelimit.MaxPixels || height > imagelimit.MaxPixels {
		return c, fmt.Errorf("JPEG XR dimensions %dx%d exceed the pixel limit", width, height)
	}
	c.width, c.height = int(width), int(height)
	if err := imagelimit.Dimensions(c.width, c.height); err != nil {
		return c, err
	}
	// A.7.19 defaults absent and reserved orientation values to identity.
	if o := values[tagOrientation]; o <= 7 {
		c.orientation = int(o)
	}
	guidOffset := int64(values[tagPixelFormat])
	guidSpan := byteSpan{guidOffset, guidOffset + 16}
	if guidOffset&1 != 0 || guidOffset < fileHeaderSize || guidSpan.end > limit || guidSpan.overlaps(ifd) {
		return c, errors.New("invalid JPEG XR pixel format GUID offset")
	}
	c.primary = byteSpan{start: int64(values[tagImageOffset])}
	c.primary.end = c.primary.start + int64(values[tagImageLength])
	if values[tagImageLength] == 0 {
		c.primary.end = limit
	}
	if !validCodestreamSpan(c.primary, ifd, guidSpan, limit) {
		return c, errors.New("invalid JPEG XR image codestream offset or length")
	}
	alphaOffset, hasAlphaOffset := values[tagAlphaOffset]
	alphaLength, hasAlphaLength := values[tagAlphaLength]
	if hasAlphaOffset != hasAlphaLength {
		return c, errors.New("JPEG XR separate alpha needs both an offset and a byte count")
	}
	// Early containers can include two zero placeholders on interleaved images.
	if alphaOffset != 0 || alphaLength != 0 {
		c.alpha = byteSpan{int64(alphaOffset), int64(alphaOffset) + int64(alphaLength)}
		// jxrlib's container writer stored the end offset in this tag. Accept
		// that convention when the value is exactly the known end of the file.
		if size >= 0 && c.alpha.end > size && int64(alphaLength) == size {
			c.alpha.end = size
		}
		if !validCodestreamSpan(c.alpha, ifd, guidSpan, limit) || c.alpha.overlaps(c.primary) {
			return c, errors.New("invalid JPEG XR separate alpha codestream offset or length")
		}
	}
	c.imageBands, c.alphaBands = -1, -1
	if bands, ok := values[tagImageBands]; ok && bands <= 3 {
		c.imageBands = int(bands)
	}
	if bands, ok := values[tagAlphaBands]; ok && bands <= 3 {
		c.alphaBands = int(bands)
	}
	var guid [16]byte
	if _, err := source.ReadAt(guid[:], guidOffset); err != nil {
		return c, fmt.Errorf("JPEG XR pixel format GUID: %w", err)
	}
	c.format, err = lookupPixelFormat(guid)
	if err != nil {
		return c, err
	}
	if hasAlphaOffset && !c.format.alpha {
		return c, errors.New("JPEG XR separate alpha declared by a pixel format without alpha")
	}
	bytesPerPixel := c.format.sampleBytes() * c.format.imageChannels()
	if _, err := imagelimit.Bytes(c.width, c.height, bytesPerPixel); err != nil {
		return c, err
	}
	return c, nil
}

func validCodestreamSpan(stream, ifd, guid byteSpan, limit int64) bool {
	return stream.start >= fileHeaderSize && stream.end-stream.start >= 8 && stream.end <= limit &&
		!stream.overlaps(ifd) && !stream.overlaps(guid)
}

// DecodeConfig reads the first image's IFD and pixel-format GUID. It does not
// read the codestream in files where these fields precede it.
func DecodeConfig(r io.Reader) (image.Config, error) {
	if r == nil {
		return image.Config{}, errors.New("jpegxr: nil reader")
	}
	if seeker, ok := r.(io.ReadSeeker); ok {
		start, err := seeker.Seek(0, io.SeekCurrent)
		if err == nil {
			source := configSeeker{r: seeker, start: start}
			c, err := readContainer(&source, -1)
			if err != nil {
				return image.Config{}, err
			}
			if _, err := seeker.Seek(start+source.readEnd, io.SeekStart); err != nil {
				return image.Config{}, err
			}
			return c.config(), nil
		}
	}
	c, err := readContainer(&configStream{r: r}, -1)
	if err != nil {
		return image.Config{}, err
	}
	return c.config(), nil
}

type configSeeker struct {
	r       io.ReadSeeker
	start   int64
	readEnd int64
}

func (s *configSeeker) ReadAt(p []byte, offset int64) (int, error) {
	// Start can refer to a container embedded at the reader's current position.
	if s.start < 0 || offset+int64(len(p)) > 1<<63-1-s.start {
		return 0, errors.New("invalid JPEG XR reader position")
	}
	if _, err := s.r.Seek(s.start+offset, io.SeekStart); err != nil {
		return 0, err
	}
	n, err := io.ReadFull(s.r, p)
	s.readEnd = max(s.readEnd, offset+int64(n))
	return n, err
}

// JPEG XR allows an IFD to reference bytes preceding it, so retain the first
// MiB of a forward-only reader. Gaps beyond that are discarded with fixed
// memory. Nonsequential metadata beyond the retained prefix requires seeking.
type configStream struct {
	r      io.Reader
	offset int64
	prefix bytes.Buffer
}

func (s *configStream) ReadAt(p []byte, offset int64) (int, error) {
	const prefixLimit = 1 << 20
	cached := int64(s.prefix.Len())
	var n int
	if offset < cached {
		n = copy(p, s.prefix.Bytes()[offset:])
		if n == len(p) {
			return n, nil
		}
		offset += int64(n)
	}
	if offset < s.offset {
		return n, fmt.Errorf("%w: JPEG XR metadata beyond the retained stream prefix requires a seekable reader", ErrUnsupported)
	}
	if offset > s.offset && s.offset < prefixLimit {
		nRead, err := io.CopyN(&s.prefix, s.r, min(offset, prefixLimit)-s.offset)
		s.offset += nRead
		if err != nil {
			return n, err
		}
	}
	if offset > s.offset {
		nRead, err := io.CopyN(io.Discard, s.r, offset-s.offset)
		s.offset += nRead
		if err != nil {
			return n, err
		}
	}
	read, err := io.ReadFull(s.r, p[n:])
	if s.offset < prefixLimit {
		s.prefix.Write(p[n : n+min(read, int(prefixLimit-s.offset))])
	}
	s.offset += int64(read)
	return n + read, err
}
