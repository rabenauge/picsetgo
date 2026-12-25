package picsetgo

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"sync"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"golang.org/x/image/draw"
)

// EntryKind distinguishes storage and playback roles within a collection.
type EntryKind string

const (
	EntryImage           EntryKind = "image"
	EntryPage            EntryKind = "page"
	EntryFrame           EntryKind = "frame"
	EntryLayer           EntryKind = "layer"
	EntryIcon            EntryKind = "icon"
	EntryTexture         EntryKind = "texture"
	EntryMipLevel        EntryKind = "mipLevel"
	EntryPreview         EntryKind = "preview"
	EntryGainMap         EntryKind = "gainMap"
	EntryPart            EntryKind = "part"
	MaxCollectionEntries           = 65535
)

var ErrEntryIndex = errors.New("collection entry index out of range")

// EntryInfo is a header-only snapshot. Width and Height may be unknown (0).
// Index selects an entry. SourceIndex is its zero-based index in the
// underlying directory, texture table or playback sequence. Delay is in
// centiseconds, as in AnimationFrame.
type EntryInfo struct {
	Index       int       `json:"index"`
	Kind        EntryKind `json:"kind"`
	Format      string    `json:"format"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	Orientation int       `json:"orientation,omitempty"` // EXIF orientation of a TIFF page or MPO view, when present.
	SourceIndex int       `json:"sourceIndex"`
	Name        string    `json:"name,omitempty"`
	Level       int       `json:"level,omitempty"`
	Layer       int       `json:"layer,omitempty"` // Zero-based texture layer, cube face or FITS plane.
	Delay       int       `json:"delay,omitempty"`
	Ticks       uint32    `json:"ticks,omitempty"`
	TimeBase    uint32    `json:"timeBase,omitempty"`
	X           int       `json:"x,omitempty"`
	Y           int       `json:"y,omitempty"`
	HotspotX    int       `json:"hotspotX,omitempty"`
	HotspotY    int       `json:"hotspotY,omitempty"`
}

// CollectionDecoder is an optional extension to Decoder. Index headers
// without decoding pixels. Return nil, nil for ordinary stills.
type CollectionDecoder interface {
	CollectionEntries(data []byte) ([]CollectionEntry, error)
}

// CollectionEntry binds an immutable descriptor to a deferred raster read.
// Decode must respect limits before allocating and must not mutate the input.
// A nil Decode uses the format's normal decoder for a primary image.
type CollectionEntry struct {
	Info   EntryInfo
	Decode func(DecodeLimits) (*Image, error)
}

// Collection retains encoded bytes, never a cache of decoded entries.
// Closing releases the input and index. Images already returned remain valid.
type Collection struct {
	registry *registryFactory
	mu       sync.RWMutex
	data     []byte
	entries  []CollectionEntry
}

// OpenCollection buffers a bounded file and closes it before returning.
func OpenCollection(path string) (*Collection, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return OpenCollectionReader(f)
}

// OpenCollectionReader reads a bounded stream. The caller owns r.
func OpenCollectionReader(r io.Reader) (*Collection, error) {
	if nilInterface(r) {
		return nil, errors.New("nil collection reader")
	}
	b, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return OpenCollectionBytes(b)
}

// OpenCollectionBytes borrows data. Keep it unchanged until Close and
// completion of any concurrent reads.
func OpenCollectionBytes(data []byte) (*Collection, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, ErrInputTooLarge
	}
	d := selectDecoder(data, registeredDecoders())
	if d == nil {
		return nil, image.ErrFormat
	}
	var entries []CollectionEntry
	var err error
	if provider, ok := d.(CollectionDecoder); ok {
		entries, err = provider.CollectionEntries(data)
	}
	if err == nil && entries == nil {
		var cfg image.Config
		cfg, err = imageConfig(d, data)
		entries = []CollectionEntry{{Info: EntryInfo{Kind: EntryImage, Width: cfg.Width, Height: cfg.Height}}}
	}
	if err == nil && (len(entries) == 0 || len(entries) > MaxCollectionEntries) {
		err = fmt.Errorf("invalid collection size %d", len(entries))
	}
	if err != nil {
		return nil, &DecodeError{Format: d.Format(), Err: err}
	}
	for i := range entries {
		entries[i].Info.Index = i
		entries[i].Info.Format = d.Format()
	}

	return &Collection{data: data, entries: entries, registry: collectionRegistry.Load()}, nil
}

func (c *Collection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data, c.entries = nil, nil
	return nil
}

func (c *Collection) Len() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}

func (c *Collection) entry(index int) (CollectionEntry, []byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.entries == nil {
		return CollectionEntry{}, nil, os.ErrClosed
	}
	if index < 0 || index >= len(c.entries) {
		return CollectionEntry{}, nil, fmt.Errorf("%w: %d", ErrEntryIndex, index)
	}
	return c.entries[index], c.data, nil
}

func (c *Collection) Info(index int) (EntryInfo, error) {
	e, _, err := c.entry(index)
	return e.Info, err
}

// Entries returns independent descriptors in the same order as Info.
func (c *Collection) Entries() []EntryInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]EntryInfo, len(c.entries))
	for i, e := range c.entries {
		out[i] = e.Info
	}
	return out
}

func (c *Collection) Decode(index int) (*Image, error) {
	return c.DecodeWithLimits(index, DecodeLimits{})
}

// DecodeOriented decodes a full entry and applies its EXIF display orientation.
// Unlike Preview this retains animation and does not substitute a thumbnail.
func (c *Collection) DecodeOriented(index int) (*Image, error) {
	e, b, err := c.entry(index)
	if err != nil {
		return nil, err
	}
	img, err := e.decode(b, DecodeLimits{})
	if err != nil {
		return nil, err
	}
	return e.orient(img, b), nil
}

func (e CollectionEntry) orient(img *Image, b []byte) *Image {
	if e.Info.Kind == EntryPage {
		return img.oriented(e.Info.Orientation)
	}
	if e.Decode == nil || e.Info.Kind == EntryFrame {
		return img.AutoOrient(b)
	}
	return img
}

func (c *Collection) DecodeWithLimits(index int, l DecodeLimits) (*Image, error) {
	e, b, err := c.entry(index)
	if err != nil {
		return nil, err
	}
	return e.decode(b, l)
}

func (e CollectionEntry) decode(b []byte, l DecodeLimits) (*Image, error) {
	l, err := l.normalized()
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > l.MaxInputBytes {
		return nil, ErrInputTooLarge
	}
	if e.Decode == nil {
		return DecodeWithLimits(b, l)
	}
	if e.Info.Width > 0 && e.Info.Height > 0 {
		if err := l.CheckRaster(e.Info.Width, e.Info.Height, 4); err != nil {
			return nil, err
		}
	}
	img, err := e.Decode(l)
	if err != nil {
		return nil, &DecodeError{Format: e.Info.Format, Err: fmt.Errorf("entry %d: %w", e.Info.Index, err)}
	}
	if img == nil || nilInterface(img.Image) {
		return nil, errors.New("collection decoder returned no image")
	}
	size := img.Bounds().Size()
	if err := l.CheckRaster(size.X, size.Y, rasterBytes(img.ColorModel())); err != nil {
		return nil, err
	}
	return img, nil
}

// Preview fits the selected entry into the requested box. For independent
// entries the full source raster must fit the supplied decode budget.
func (c *Collection) Preview(index int, o PreviewOptions) (*Image, error) {
	e, b, err := c.entry(index)
	if err != nil {
		return nil, err
	}
	if e.Decode == nil {
		return DecodePreviewBytes(context.Background(), b, o)
	}
	if o.MaxWidth < 0 || o.MaxHeight < 0 {
		return nil, ErrDecodeLimit
	}
	img, err := e.decode(b, o.Limits())
	if err != nil {
		return nil, err
	}
	img.Frames = nil
	if o.AutoOrient {
		img = e.orient(img, b)
	}
	if o.FullSize {
		return img, nil
	}
	if o.MaxWidth == 0 {
		o.MaxWidth = 1024
	}
	if o.MaxHeight == 0 {
		o.MaxHeight = 1024
	}
	if size := o.fit(img.Bounds().Size()); size != img.Bounds().Size() {
		dst := image.NewNRGBA(image.Rectangle{Max: size})
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img.Image, img.Bounds(), draw.Src, nil)
		img.Image = dst
	}
	return img, nil
}
