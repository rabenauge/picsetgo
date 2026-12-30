package texture

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// Adapter selects a read-only container by its registry key.
type Adapter struct{ Format string }

var readers = map[string]func(*document) error{
	"gtx": (*document).nintendo, "xtx": (*document).nintendo, "bflim": (*document).nintendo, "txtr": (*document).nintendo,
	"bclim": (*document).ctr, "ctpk": (*document).ctr, "gxt": (*document).gxt,
	"astc": (*document).astc, "pkm": (*document).pkm, "basis": (*document).basis,
	"gnf": (*document).gnf, "bntx": (*document).bntx, "blp": (*document).blp, "vtf": (*document).vtf, "pvr": (*document).pvr,
	"tim": (*document).tim, "tim2": (*document).tim2, "gim": (*document).gim,
	"tpl": (*document).tpl, "bti": (*document).bti, "tex0": (*document).tex0,
	"gvr": (*document).sega, "xvr": (*document).sega,
}

func (a Adapter) Capabilities() metadata.Capabilities {
	c := metadata.Capabilities{Format: a.Format, CanRead: readers[a.Format] != nil,
		SupportedStandards: []string{strings.ToUpper(a.Format)}, SupportsRawMetadata: a.Format == "pvr"}
	if a.Format == "pvr" {
		c.NativeEdit = "blocks"
	}
	return c.Describe()
}

var (
	le        = binary.LittleEndian
	be        = binary.BigEndian
	errHeader = errors.New("invalid texture header")
)

func u16(b []byte) uint32   { return uint32(le.Uint16(b)) }
func big16(b []byte) uint32 { return uint32(be.Uint16(b)) }
func u24(b []byte) uint32   { return u16(b) | uint32(b[2])<<16 }

type document struct {
	index     int
	ctx       context.Context
	src       io.Reader
	at        io.ReaderAt
	base      int64
	prefix    []byte
	m         metadata.Metadata
	t         metadata.TextureMetadata
	w, h      uint32
	pvrBlocks []PVRBlock
}

// Seekable sources only need small windows, even for distant tables. Buffer
// just the requested prefix on pipes, where palette offsets may go backwards.
const maxPrefix = 16 << 20

func (d *document) read(off int64, n int) ([]byte, error) {
	if err := d.ctx.Err(); err != nil {
		return nil, err
	}
	if off < 0 || n < 0 || n > maxPrefix || off > math.MaxInt64-int64(n)-d.base {
		return nil, errHeader
	}
	if d.at != nil {
		b := make([]byte, n)
		_, err := d.at.ReadAt(b, d.base+off)
		return b, err
	}
	end := off + int64(n)
	if end > maxPrefix {
		return nil, fmt.Errorf("%w: texture metadata beyond stream limit", metadata.ErrUnsupported)
	}
	if missing := int(end) - len(d.prefix); missing > 0 {
		start := len(d.prefix)
		d.prefix = append(d.prefix, make([]byte, missing)...)
		if _, err := io.ReadFull(d.src, d.prefix[start:]); err != nil {
			return nil, err
		}
	}
	return d.prefix[off:end], nil
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	return a.read(ctx, src, 0)
}

func (a Adapter) read(ctx context.Context, src io.Reader, index int) (*metadata.Metadata, error) {
	d, err := a.inspect(ctx, src, index)
	if err != nil {
		return nil, err
	}
	return d.m.WithDetails(), nil
}

func (a Adapter) inspect(ctx context.Context, src io.Reader, index int) (*document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parse := readers[a.Format]
	if parse == nil {
		return nil, metadata.ErrUnsupported
	}
	if src == nil {
		return nil, errors.New("missing texture input")
	}
	d := document{index: index, ctx: ctx, src: streamio.WithContext(ctx, src)}
	if r, ok := src.(interface {
		io.ReaderAt
		io.Seeker
	}); ok {
		if pos, err := r.Seek(0, io.SeekCurrent); err == nil && pos >= 0 {
			d.at, d.base = r, pos
		}
	}
	d.m.Format = a.Format
	d.t = metadata.TextureMetadata{Type: "2D", TextureCount: 1, FaceCount: 1, MipmapCount: 1, ByteOrder: "little", NativeFlags: map[string]uint32{}}
	if err := parse(&d); err != nil {
		return nil, fmt.Errorf("%s: %w", a.Format, err)
	}
	t := &d.t
	maxLevels := uint32(bits.Len32(max(d.w, d.h, t.Depth)))
	if d.w == 0 || d.h == 0 || d.w > math.MaxInt32 || d.h > math.MaxInt32 ||
		t.TextureCount == 0 || t.MipmapCount > maxLevels || t.MipmapCount == 0 && !t.HasMipmaps {
		return nil, fmt.Errorf("%s: invalid dimensions, texture count or mipmap count", a.Format)
	}
	if t.FaceCount >= 6 {
		if t.Depth > 1 {
			return nil, errHeader
		}
		t.Type = "cubemap"
	} else if t.Depth > 1 {
		t.Type = "3D"
	}
	if t.MipmapCount > 0 && len(t.MipmapLevels) == 0 {
		t.MipmapLevels = textureinfo.Levels(d.w, d.h, t.Depth, t.MipmapCount)
	}

	textureinfo.Storage(t)
	d.m.Width, d.m.Height, d.m.Texture = int(d.w), int(d.h), t
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &d, nil
}

// Preserve a numeric identifier if a layout has no known name.
func (d *document) unknown(id uint32) {
	d.t.TextureFormat = fmt.Sprintf("%#x", id)
	d.m.Warnings = append(d.m.Warnings, fmt.Sprintf("unknown %s texture format %#x", d.m.Format, id))
}

// Some containers store a presence flag without an exact level count.
func (d *document) mipFlag(present bool) {
	if present {
		d.t.HasMipmaps, d.t.MipmapCount = true, 0
	}
}
