package iff

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"math/bits"
	"reflect"
	"slices"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// ANIMEncoder preserves decoded HAM animations and writes indexed IFF ANIM
// with double-buffered ANIM-5 deltas.
type ANIMEncoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(ANIMEncoder{}); err != nil {
		panic(err)
	}
}

func (ANIMEncoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (ANIMDecoder{}).FormatInfo()
	info.Extensions = []string{".anim"}
	info.MimeTypes = []string{"video/x-anim"}
	return picsetgo.ExportFormatInfo{FormatInfo: info, SupportsAnimation: true, SupportsTransparency: true, MaxBitDepth: 8}
}

type animExportFrame struct {
	raster             *exportRaster
	absolute, relative uint32
	formSize           int
	chunks             []amigaplanar.Chunk
}

func (ANIMEncoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return nativeexport.InvalidOptions("ANIM does not accept format options")
	}
	if nativeexport.NilWriter(w) || img == nil || missingANIMImage(img.Image) {
		return nativeexport.InvalidOptions("ANIM requires a writer and image")
	}
	metadata, err := exportBitmapMetadata(img.Meta)
	if err != nil {
		return err
	}
	if source, ok := img.Hardware.(*hamAnimation); ok && source.matches(img) {
		return source.encode(w, img.Frames, metadata)
	}
	anim, err := prepareANIMExport(img)
	if err != nil {
		return err
	}
	total, err := anim.pack(metadata)
	if err != nil {
		return err
	}
	if err := writeANIMFormHeader(w, "ANIM", total-8); err != nil {
		return err
	}
	for _, f := range anim.frames {
		if err := writeANIMFormHeader(w, "ILBM", f.formSize); err != nil {
			return err
		}
		for _, chunk := range f.chunks {
			if err := writeExportChunk(w, chunk.ID, chunk.Data); err != nil {
				return err
			}
		}
	}
	return nil
}

type animExport struct {
	frames              []animExportFrame
	width, height       int
	planes, transparent int
	masking             byte
}

// All frames use the same geometry, depth and transparency representation.
// Determine them from the visible snapshots before packing any bitplanes.
func prepareANIMExport(img *picsetgo.Image) (*animExport, error) {
	frames := img.Frames
	if len(frames) == 0 {
		frames = []picsetgo.AnimationFrame{{Image: img.Image}}
	}
	bounds := img.Bounds()
	var canvas *gifCanvas
	if img.Format == "gif" && len(img.Frames) != 0 {
		var err error
		canvas, err = newGIFCanvas(img)
		if err != nil {
			return nil, err
		}
		bounds = canvas.image.Bounds()
	}
	width, height := bounds.Dx(), bounds.Dy()
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil || bounds.Empty() || width > math.MaxUint16 || height > math.MaxUint16 {
		return nil, nativeexport.Invalid("dimensions", "ANIM canvas exceeds bitmap dimensions or pixel limit", -1, -1, 0, 0)
	}
	// Match the decoder's aggregate full-frame pixel budget. Also account for
	// per-frame records in animations made up of many very small images.
	if _, err := imagelimit.Bytes(pixels, len(frames), 4); err != nil {
		return nil, nativeexport.Invalid("dimensions", "ANIM decoded frames exceed the byte limit", -1, -1, 0, 0)
	}
	retained, err := imagelimit.Bytes(len(frames), 256)
	if err != nil {
		return nil, err
	}
	out := make([]animExportFrame, len(frames))
	highest := 0
	hasAlpha := false
	var clock animExportClock
	for i, frame := range frames {
		src := frame.Image
		if missingANIMImage(src) {
			return nil, fmt.Errorf("ANIM frame %d: %w", i, nativeexport.Invalid("frame", "missing frame image", -1, -1, 0, 0))
		}
		if canvas != nil {
			src, err = canvas.draw(src, i)
			if err != nil {
				return nil, fmt.Errorf("ANIM frame %d: %w", i, err)
			}
		}
		if src.Bounds().Empty() || src.Bounds().Size() != bounds.Size() {
			return nil, fmt.Errorf("ANIM frame %d: %w", i, nativeexport.Invalid("dimensions", "frame must match the canvas dimensions", -1, -1, 0, 0))
		}
		if p, ok := src.(*image.Paletted); ok && !validPalettedStorage(p) {
			return nil, fmt.Errorf("ANIM frame %d: %w", i, nativeexport.Invalid("frame", "incomplete paletted frame pixels", -1, -1, 0, 0))
		}
		start := clock.ticks
		ticks, err := clock.advance(frame.Delay)
		if err != nil {
			return nil, fmt.Errorf("ANIM frame %d: %w", i, err)
		}
		raster, err := prepareExportRaster(&picsetgo.Image{Image: src}, 256, true)
		if err != nil {
			return nil, fmt.Errorf("ANIM frame %d: %w", i, err)
		}
		retained, err = imagelimit.Add(retained, len(raster.indices), len(raster.alpha), cap(raster.palette)*4)
		if err != nil {
			return nil, err
		}
		out[i] = animExportFrame{raster: raster, absolute: start, relative: ticks}
		hasAlpha = hasAlpha || raster.hasMask
		highest = max(highest, int(slices.Max(raster.indices)))
	}

	mask := byte(maskNone)
	transparent := 0
	if hasAlpha {
		var fullPalette []color.NRGBA
		if highest == 255 {
			fullPalette = reserveANIMIndex255(out)
		}
		if fullPalette == nil {
			mask = maskHasTransparent
			transparent = min(highest+1, 255)
			highest = transparent
		} else {
			mask = maskHasMask
			keepANIMMaskPalette(out, fullPalette)
		}
	}
	return &animExport{frames: out, width: width, height: height, planes: max(1, bits.Len(uint(highest))), masking: mask, transparent: transparent}, nil
}

// Preserve all opaque pixels while freeing a common transparent register.
// Each frame has its own palette, so the available slot can differ by frame.
// If a frame needs every register, return its palette for the masked bitmaps.
func reserveANIMIndex255(frames []animExportFrame) []color.NRGBA {
	for _, f := range frames {
		r := f.raster
		if len(r.palette) != 256 {
			continue
		}
		var used [256]bool
		for i, index := range r.indices {
			if r.alpha[i] != 0 {
				used[index] = true
			}
		}
		if !used[255] {
			continue
		}
		free := slices.Index(used[:], false)
		if free < 0 {
			return r.palette
		}
		r.palette[free] = r.palette[255]
		for i, index := range r.indices {
			if index == 255 {
				r.indices[i] = byte(free)
			}
		}
	}
	return nil
}

// Some players retain the first palette when loading a masked keyframe.
// Keep its register assignments when a frame uses the same opaque colors.
func keepANIMMaskPalette(frames []animExportFrame, base []color.NRGBA) {
	indices := make(map[color.NRGBA]byte, len(base))
	for i, c := range base {
		indices[c] = byte(i)
	}
	for _, f := range frames {
		r := f.raster
		if slices.Equal(r.palette, base) {
			continue
		}
		var remap [256]byte
		var available [256]bool
		for i, c := range r.palette {
			remap[i], available[i] = indices[c]
		}
		fits := true
		for i, index := range r.indices {
			if r.alpha[i] != 0 && !available[index] {
				fits = false
				break
			}
		}
		if fits {
			for i, index := range r.indices {
				r.indices[i] = remap[index]
			}
			r.palette = base
		}
	}
}

// Prepare sized nested FORMs so output works with unseekable writers. Only
// the two most recent unpacked bitmaps are needed as future delta references.
func (a *animExport) pack(metadata bitmapExportMetadata) (int, error) {
	total := 12
	bmhd := animBitmapHeader(a.width, a.height, a.planes, a.masking, a.transparent)
	bmhd[14], bmhd[15] = metadata.aspect(1, 1)
	if a.masking == maskHasMask {
		bmhd[10] = 1
	}
	var references [2][]byte
	var lastCMAP []byte
	rowBytes := ((a.width + 15) / 16) * 2
	for i := range a.frames {
		f := &a.frames[i]
		raster := f.raster
		f.raster = nil
		body, err := a.body(raster, rowBytes)
		if err != nil {
			return 0, err
		}
		var delta []byte
		// ANIM-5 readers support up to eight stored planes. Keep the
		// independent ninth opacity plane in ByteRun1 keyframes.
		if a.masking != maskHasMask {
			if i > 0 {
				source := max(0, i-2)
				delta = encodeANIM5Delta(references[source%2], body, rowBytes, a.planes, a.height)
			}
			references[i%2] = body
		}
		palette := make([]byte, 3*(1<<a.planes))
		for j, c := range raster.palette {
			palette[3*j], palette[3*j+1], palette[3*j+2] = c.R, c.G, c.B
		}
		if delta != nil && bytes.Equal(palette, lastCMAP) {
			palette = nil
		} else {
			lastCMAP = palette
			// A partial CMAP updates just the opaque registers. Rewriting
			// the transparent register can reset its alpha in legacy players.
			if delta != nil && a.masking == maskHasTransparent {
				palette = palette[:3*a.transparent]
			}
		}
		f.setChunks(bmhd, palette, body, delta, metadata.chunks)
		// Image-level metadata chunks belong to the initial ILBM.
		metadata.chunks = nil
		f.formSize = 4
		for _, chunk := range f.chunks {
			f.formSize, err = imagelimit.Add(f.formSize, 8, len(chunk.Data), len(chunk.Data)%2)
			if err != nil {
				return 0, err
			}
		}
		total, err = imagelimit.Add(total, 8, f.formSize)
		if err != nil {
			return 0, err
		}
	}
	return total, nil
}

func (a *animExport) body(raster *exportRaster, rowBytes int) ([]byte, error) {
	raster.planes = a.planes
	if a.masking == maskHasTransparent && raster.hasMask {
		for i, alpha := range raster.alpha {
			if alpha == 0 {
				raster.indices[i] = byte(a.transparent)
			}
		}
	}
	raster.hasMask = a.masking == maskHasMask
	storedPlanes := a.planes
	if raster.hasMask {
		storedPlanes++
	}
	size, err := imagelimit.Bytes(rowBytes, storedPlanes, a.height)
	if err != nil {
		return nil, err
	}
	var body []byte
	if !raster.hasMask {
		body = make([]byte, 0, size)
	}
	err = raster.rows(raster.hasMask, func(row []byte) error {
		body = append(body, row...)
		return nil
	})
	return body, err
}

func (f *animExportFrame) setChunks(bmhd, palette, body, delta []byte, metadata []amigaplanar.Chunk) {
	anhd := make([]byte, 40)
	copy(anhd[2:6], bmhd[:4]) // full bitmap width and height
	binary.BigEndian.PutUint32(anhd[10:], f.absolute)
	binary.BigEndian.PutUint32(anhd[14:], f.relative)
	bitmap := amigaplanar.Chunk{ID: "BODY", Data: body}
	if delta == nil {
		f.chunks = append(f.chunks, amigaplanar.Chunk{ID: "BMHD", Data: bmhd})
	} else {
		anhd[0] = 5
		bitmap = amigaplanar.Chunk{ID: "DLTA", Data: delta}
	}
	f.chunks = append(f.chunks, amigaplanar.Chunk{ID: "ANHD", Data: anhd})
	if palette != nil {
		f.chunks = append(f.chunks, amigaplanar.Chunk{ID: "CMAP", Data: palette})
	}
	f.chunks = append(f.chunks, metadata...)
	f.chunks = append(f.chunks, bitmap)
}

func validPalettedStorage(p *image.Paletted) bool {
	width, height := p.Rect.Dx(), p.Rect.Dy()
	return !p.Rect.Empty() && width > 0 && height > 0 && p.Stride >= width && len(p.Pix) >= width && (len(p.Pix)-width)/p.Stride >= height-1
}

func missingANIMImage(img image.Image) bool {
	return img == nil || reflect.ValueOf(img).Kind() == reflect.Pointer && reflect.ValueOf(img).IsNil()
}

// Round the cumulative playback time, retaining at least one display tick
// per frame. Rounding durations in isolation would accumulate timing drift.
type animExportClock struct {
	centiseconds uint64
	ticks        uint32
}

func (c *animExportClock) advance(delay int) (uint32, error) {
	if delay == 0 {
		delay = 10
	}
	const maxCentiseconds = (uint64(math.MaxUint32)*5 + 2) / 3
	if delay < 0 || uint64(delay) > maxCentiseconds-c.centiseconds {
		return 0, nativeexport.Invalid("frame-delay", "ANIM delay exceeds its 60 Hz timeline range", -1, -1, 0, 0)
	}
	c.centiseconds += uint64(delay)
	end := max((c.centiseconds*3+2)/5, uint64(c.ticks)+1)
	if end > math.MaxUint32 {
		return 0, nativeexport.Invalid("frame-delay", "ANIM timing exceeds its 60 Hz timeline range", -1, -1, 0, 0)
	}
	duration := uint32(end) - c.ticks
	c.ticks = uint32(end)
	return duration, nil
}

func animBitmapHeader(width, height, planes int, mask byte, transparent int) []byte {
	h := make([]byte, 20)
	binary.BigEndian.PutUint16(h, uint16(width))
	binary.BigEndian.PutUint16(h[2:], uint16(height))
	h[8], h[9] = byte(planes), mask
	binary.BigEndian.PutUint16(h[12:], uint16(transparent))
	if width <= math.MaxInt16 {
		binary.BigEndian.PutUint16(h[16:], uint16(width))
	}
	if height <= math.MaxInt16 {
		binary.BigEndian.PutUint16(h[18:], uint16(height))
	}
	return h
}

func writeANIMFormHeader(w io.Writer, kind string, size int) error {
	h := []byte("FORM\x00\x00\x00\x00" + kind)
	binary.BigEndian.PutUint32(h[4:], uint32(size))
	return nativeexport.Write(w, h)
}
