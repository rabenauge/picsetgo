package metadata

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strings"
	"unicode/utf16"
)

// MaxICCSize bounds both stored and decompressed profiles.
const MaxICCSize = 16 << 20

// ICCWriter assigns a profile without converting image samples. A nil
// profile removes the declaration. Adapters validate before writing.
type ICCWriter interface {
	RewriteICC(context.Context, io.Reader, io.Writer, []byte) error
}

// ValidateICCProfile checks the header, tag directory and, when known,
// the image color model. It does not evaluate color transforms.
func ValidateICCProfile(b []byte, model string) error {
	be := binary.BigEndian.Uint32
	if len(b) < 132 || len(b) > MaxICCSize || int(be(b)) != len(b) || string(b[36:40]) != "acsp" || be(b[64:]) > 3 {
		return fmt.Errorf("%w: invalid ICC header or size", ErrInvalidPatch)
	}
	if (b[8] != 2 && b[8] != 4) || (string(b[20:24]) != "XYZ " && string(b[20:24]) != "Lab ") {
		return fmt.Errorf("%w: expected an ICC v2 or v4 profile with XYZ or Lab connection space", ErrInvalidPatch)
	}
	switch string(b[12:16]) {
	case "scnr", "mntr", "prtr", "spac":
	default:
		return fmt.Errorf("%w: ICC profile class cannot describe an image", ErrInvalidPatch)
	}
	n := be(b[128:])
	if n > uint32((len(b)-132)/12) {
		return fmt.Errorf("%w: truncated ICC directory", ErrInvalidPatch)
	}
	for i := range n {
		t := b[132+12*i:]
		off, size := be(t[4:]), be(t[8:])
		if off < 132+12*n || off%4 != 0 || off > uint32(len(b)) || size < 8 || size > uint32(len(b))-off {
			return fmt.Errorf("%w: invalid ICC tag range", ErrInvalidPatch)
		}
	}
	space := string(b[16:20])
	switch model {
	case "RGB", "RGBA", "YCbCr", "YCbCrA", "Indexed", "Palette":
		model = "RGB "
	case "Gray", "GrayAlpha", "Bitmap":
		model = "GRAY"
	case "CMYK":
	case "Lab":
		model = "Lab "
	default:
		model = ""
	}
	if strings.TrimSpace(space) == "" || space == "\x00\x00\x00\x00" || model != "" && model != space {
		return fmt.Errorf("%w: ICC color space %q incompatible with %q", ErrInvalidPatch, space, model)
	}
	return nil
}

func (c *ColorMetadata) describeICC() {
	b := c.ICCProfile
	if ValidateICCProfile(b, "") != nil {
		return
	}
	be := binary.BigEndian.Uint32
	c.ICCColorSpace = strings.TrimSpace(string(b[16:20]))
	c.RenderingIntent = new(be(b[64:]))
	haveName := false
	for i := range be(b[128:]) {
		t := b[132+i*12:]
		off := be(t[4:])
		data := b[off : off+be(t[8:])]
		switch string(t[:4]) {
		case "desc":
			if haveName {
				continue
			}
			haveName = true
			if name := iccName(data); name != "" {
				c.ICCProfileName = name
			}
		case "cicp":
			if len(data) == 12 && string(data[:4]) == "cicp" && c.CICP == nil {
				c.SetCICP(CICP{uint16(data[8]), uint16(data[9]), uint16(data[10]), data[11] == 1})
			}
		}
	}
}

func iccName(b []byte) string {
	if len(b) < 12 {
		return ""
	}
	n := binary.BigEndian.Uint32(b[8:])
	switch string(b[:4]) {
	case "desc":
		if n > 0 && n <= 4096 && n <= uint32(len(b)-12) {
			return strings.TrimRight(string(b[12:12+n]), "\x00")
		}
	case "mluc":
		if len(b) < 16 || binary.BigEndian.Uint32(b[12:]) != 12 || n > uint32((len(b)-16)/12) {
			return ""
		}
		// Use the first localized description in file order.
		for i := range n {
			r := b[16+i*12:]
			size, off := binary.BigEndian.Uint32(r[4:]), binary.BigEndian.Uint32(r[8:])
			if size == 0 || size%2 != 0 || size > 8192 || off < 16+n*12 || off > uint32(len(b)) || size > uint32(len(b))-off {
				continue
			}
			units := make([]uint16, size/2)
			for j := range units {
				units[j] = binary.BigEndian.Uint16(b[int(off)+2*j:])
			}
			return strings.TrimRight(string(utf16.Decode(units)), "\x00")
		}
	}
	return ""
}

// SetICCProfile inserts or replaces the embedded profile.
func (r *Registry) SetICCProfile(ctx context.Context, format string, src io.Reader, dst io.Writer, profile []byte) error {
	if profile == nil {
		return fmt.Errorf("%w: missing ICC profile", ErrInvalidPatch)
	}
	return r.rewriteICC(ctx, format, src, dst, profile)
}

func (r *Registry) RemoveICCProfile(ctx context.Context, format string, src io.Reader, dst io.Writer) error {
	return r.rewriteICC(ctx, format, src, dst, nil)
}

func (r *Registry) rewriteICC(ctx context.Context, format string, src io.Reader, dst io.Writer, profile []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	e, err := r.lookup(format)
	if err != nil {
		return err
	}
	w, ok := e.adapter.(ICCWriter)
	if !ok {
		return fmt.Errorf("%w: %s ICC editing", ErrUnsupported, format)
	}
	return w.RewriteICC(ctx, src, dst, profile)
}

func (r *Registry) SetICCProfileFile(ctx context.Context, format, src, dst string, profile []byte) error {
	return r.rewriteFile(ctx, format, src, dst, func(f string, in io.Reader, out io.Writer) error { return r.SetICCProfile(ctx, f, in, out, profile) })
}

func (r *Registry) RemoveICCProfileFile(ctx context.Context, format, src, dst string) error {
	return r.rewriteFile(ctx, format, src, dst, func(f string, in io.Reader, out io.Writer) error { return r.RemoveICCProfile(ctx, f, in, out) })
}
