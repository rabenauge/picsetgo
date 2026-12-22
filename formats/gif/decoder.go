// Package gif registers a decoder for GIF and animated GIF images.
// PicSetGo includes a GIF encoder by default. To edit global comments
// without decoding animation frames, see
// [github.com/rabenauge/picsetgo/metadata/gif].
package gif

import (
	"bytes"
	"compress/lzw"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	stdgif "image/gif"
	"io"
	"sync"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/collectionindex"
	playback "github.com/rabenauge/picsetgo/metadata/gif"
)

const trailingImageDataWarning = "gif: ignored trailing image data after complete frame"

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "gif" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(true), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "gif",
		Description: "GIF / animated GIF image",
		Extensions:  []string{".gif"},
		MimeTypes:   []string{"image/gif"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a")
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a GIF image")
	}
	// Each paletted frame owns one index byte per pixel. The still
	// shares the first frame and does not add another allocation.
	budget := maxGIFFramePixels
	if limits.MaxDecodedBytes > 0 {
		budget = min(budget, limits.MaxDecodedBytes)
	}
	if err := checkAnimationLimits(data, maxGIFFrames, budget); err != nil {
		return nil, err
	}
	g, err := stdgif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		if err.Error() == "gif: too much image data" {
			return d.decodeWithTrailingImageData(data)
		}
		return nil, err
	}
	if len(g.Image) == 0 || g.Image[0] == nil {
		return nil, errors.New("empty GIF")
	}

	frames := make([]picsetgo.AnimationFrame, 0, len(g.Image))
	disposal := make([]int, len(g.Image))
	for i, frame := range g.Image {
		delay := 0
		if i < len(g.Delay) {
			delay = g.Delay[i]
		}
		frames = append(frames, picsetgo.AnimationFrame{Image: frame, Delay: delay})
		if i < len(g.Disposal) {
			disposal[i] = int(g.Disposal[i])
		}
	}

	return &picsetgo.Image{
		Image:  g.Image[0],
		Frames: frames,
		Format: d.Format(),
		Meta: map[string]any{
			"width":           g.Config.Width,
			"height":          g.Config.Height,
			"frames":          len(g.Image),
			"disposal":        disposal,
			"loopCount":       g.LoopCount,
			"backgroundIndex": int(g.BackgroundIndex),
			"globalPalette":   g.Config.ColorModel,
		},
	}, nil
}

func (d Decoder) decodeWithTrailingImageData(data []byte) (*picsetgo.Image, error) {
	decoder := tolerantDecoder{r: bytes.NewReader(data)}
	img, delay, err := decoder.decodeFirstFrame()
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{
		Image:    img,
		Frames:   []picsetgo.AnimationFrame{{Image: img, Delay: delay}},
		Format:   d.Format(),
		Warnings: []string{trailingImageDataWarning},
		Meta: map[string]any{
			"width":  decoder.width,
			"height": decoder.height,
			"frames": 1,
		},
	}, nil
}

type tolerantDecoder struct {
	r                   *bytes.Reader
	width               int
	height              int
	globalColorTable    color.Palette
	delay               int
	transparentIndex    byte
	hasTransparentIndex bool
}

func (d *tolerantDecoder) decodeFirstFrame() (*image.Paletted, int, error) {
	if err := d.readHeaderAndScreenDescriptor(); err != nil {
		return nil, 0, err
	}
	for {
		kind, err := d.readByte()
		if err != nil {
			return nil, 0, err
		}
		switch kind {
		case 0x21:
			if err := d.readExtension(); err != nil {
				return nil, 0, err
			}
		case 0x2c:
			img, err := d.readImage()
			return img, d.delay, err
		case 0x3b:
			return nil, 0, errors.New("gif: missing image data")
		default:
			return nil, 0, errors.New("gif: unknown block type")
		}
	}
}

func (d *tolerantDecoder) readHeaderAndScreenDescriptor() error {
	header := make([]byte, 13)
	if _, err := io.ReadFull(d.r, header); err != nil {
		return err
	}
	version := string(header[:6])
	if version != "GIF87a" && version != "GIF89a" {
		return errors.New("not a GIF image")
	}
	d.width = int(header[6]) | int(header[7])<<8
	d.height = int(header[8]) | int(header[9])<<8
	if header[10]&0x80 != 0 {
		palette, err := d.readColorTable(header[10])
		if err != nil {
			return err
		}
		d.globalColorTable = palette
	}
	return nil
}

func (d *tolerantDecoder) readExtension() error {
	label, err := d.readByte()
	if err != nil {
		return err
	}
	if label == 0xf9 {
		blockSize, err := d.readByte()
		if err != nil {
			return err
		}
		block := make([]byte, blockSize)
		if _, err := io.ReadFull(d.r, block); err != nil {
			return err
		}
		terminator, err := d.readByte()
		if err != nil {
			return err
		}
		if terminator != 0 {
			return errors.New("gif: invalid graphic control extension block terminator")
		}
		if blockSize >= 4 {
			if block[0]&0x01 != 0 {
				d.transparentIndex = block[3]
				d.hasTransparentIndex = true
			}
			d.delay = int(block[1]) | int(block[2])<<8
		}
		return nil
	}
	return d.discardSubBlocks()
}

func (d *tolerantDecoder) readImage() (*image.Paletted, error) {
	descriptor := make([]byte, 9)
	if _, err := io.ReadFull(d.r, descriptor); err != nil {
		return nil, err
	}
	left := int(descriptor[0]) | int(descriptor[1])<<8
	top := int(descriptor[2]) | int(descriptor[3])<<8
	width := int(descriptor[4]) | int(descriptor[5])<<8
	height := int(descriptor[6]) | int(descriptor[7])<<8
	fields := descriptor[8]
	if left+width > d.width || top+height > d.height {
		return nil, errors.New("gif: frame bounds larger than image bounds")
	}
	palette := d.globalColorTable
	if fields&0x80 != 0 {
		local, err := d.readColorTable(fields)
		if err != nil {
			return nil, err
		}
		palette = local
	}
	if palette == nil {
		return nil, errors.New("gif: no color table")
	}
	if d.hasTransparentIndex {
		palette = append(color.Palette(nil), palette...)
		if transparent := int(d.transparentIndex); transparent < len(palette) {
			palette[transparent] = color.RGBA{}
		}
	}
	litWidth, err := d.readByte()
	if err != nil {
		return nil, err
	}
	if litWidth < 2 || litWidth > 8 {
		return nil, errors.New("gif: pixel size in decode out of range")
	}
	img := image.NewPaletted(image.Rect(left, top, left+width, top+height), palette)
	if err := decodeGIFPixels(d.r, img.Pix, int(litWidth)); err != nil {
		return nil, err
	}
	// LZW dictionary entries expand to literals below 1<<litWidth.
	if 1<<litWidth > len(palette) {
		for _, pixel := range img.Pix {
			if int(pixel) >= len(palette) {
				return nil, errors.New("gif: invalid pixel value")
			}
		}
	}
	if fields&0x40 != 0 {
		uninterlace(img)
	}
	return img, nil
}

func (d *tolerantDecoder) readColorTable(fields byte) (color.Palette, error) {
	count := 1 << (1 + uint(fields&0x07))
	raw := make([]byte, count*3)
	if _, err := io.ReadFull(d.r, raw); err != nil {
		return nil, err
	}
	palette := make(color.Palette, count)
	for i := range palette {
		palette[i] = color.RGBA{R: raw[i*3], G: raw[i*3+1], B: raw[i*3+2], A: 0xff}
	}
	return palette, nil
}

func (d *tolerantDecoder) discardSubBlocks() error {
	for {
		size, err := d.readByte()
		if err != nil {
			return err
		}
		if size == 0 {
			return nil
		}
		if _, err := d.r.Seek(int64(size), io.SeekCurrent); err != nil {
			return err
		}
	}
}

func (d *tolerantDecoder) readByte() (byte, error) {
	value, err := d.r.ReadByte()
	if err == io.EOF {
		return 0, io.ErrUnexpectedEOF
	}
	return value, err
}

type gifLZWDecoder struct {
	reader lzw.Reader
	blocks gifSubBlockReader
}

var gifLZWPool = sync.Pool{New: func() any { return new(gifLZWDecoder) }}

func decodeGIFPixels(src *bytes.Reader, pixels []byte, litWidth int) error {
	d := gifLZWPool.Get().(*gifLZWDecoder)
	d.blocks.r = src
	d.blocks.offset, d.blocks.size = 0, 0
	d.reader.Reset(&d.blocks, lzw.LSB, litWidth)
	err := readFull(&d.reader, pixels)
	_ = d.reader.Close()
	if err == nil {
		err = d.blocks.discardRemaining()
	}
	d.blocks.r = nil
	gifLZWPool.Put(d)
	return err
}

type gifSubBlockReader struct {
	r            *bytes.Reader
	block        [255]byte
	offset, size int
}

func (r *gifSubBlockReader) readBlock() error {
	size, err := r.r.ReadByte()
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	if err != nil {
		return err
	}
	if size == 0 {
		return io.EOF
	}
	if _, err := io.ReadFull(r.r, r.block[:size]); err != nil {
		return err
	}
	r.offset, r.size = 0, int(size)
	return nil
}

func (r *gifSubBlockReader) ReadByte() (byte, error) {
	if r.offset == r.size {
		if err := r.readBlock(); err != nil {
			return 0, err
		}
	}
	value := r.block[r.offset]
	r.offset++
	return value, nil
}

func (r *gifSubBlockReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.offset == r.size {
		if err := r.readBlock(); err != nil {
			return 0, err
		}
	}
	n := copy(p, r.block[r.offset:r.size])
	r.offset += n
	return n, nil
}

func (r *gifSubBlockReader) discardRemaining() error {
	for {
		size, err := r.r.ReadByte()
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		if err != nil {
			return err
		}
		if size == 0 {
			return nil
		}
		if _, err := r.r.Seek(int64(size), io.SeekCurrent); err != nil {
			return err
		}
	}
}

func readFull(r io.Reader, b []byte) error {
	if _, err := io.ReadFull(r, b); err != nil {
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	return nil
}

func uninterlace(img *image.Paletted) {
	dx := img.Bounds().Dx()
	dy := img.Bounds().Dy()
	pixels := make([]byte, dx*dy)
	offset := 0
	for _, pass := range []struct{ skip, start int }{{8, 0}, {8, 4}, {4, 2}, {2, 1}} {
		target := pass.start * dx
		for y := pass.start; y < dy; y += pass.skip {
			copy(pixels[target:target+dx], img.Pix[offset:offset+dx])
			offset += dx
			target += dx * pass.skip
		}
	}
	img.Pix = pixels
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return stdgif.DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }

// Preview decodes only the first frame and keeps the logical screen.
func (d Decoder) Preview(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	cfg, err := stdgif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	frame, err := stdgif.Decode(bytes.NewReader(data))
	var warnings []string
	if err != nil && err.Error() == "gif: too much image data" {
		first, e := d.decodeWithTrailingImageData(data)
		if e != nil {
			return nil, e
		}
		frame, warnings, err = first.Image, first.Warnings, nil
	}
	if err != nil {
		return nil, err
	}
	canvas := image.Rect(0, 0, cfg.Width, cfg.Height)
	if frame.Bounds() != canvas {
		dst := image.NewNRGBA(canvas)
		draw.Draw(dst, frame.Bounds(), frame, frame.Bounds().Min, draw.Src)
		frame = dst
	}
	return &picsetgo.Image{Image: frame, Format: "gif", Warnings: warnings}, nil
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	a, frame, err := playback.FrameIndex(data)
	if err != nil || a == nil {
		return nil, err
	}
	return collectionindex.Frames(d.Format(), a, false, false, func(i int, l picsetgo.DecodeLimits) (image.Image, error) {
		return stdgif.Decode(bytes.NewReader(frame(i)))
	}), nil
}
