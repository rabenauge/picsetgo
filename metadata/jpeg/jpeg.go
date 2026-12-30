package jpeg

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image/jpeg"
	"io"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/internal/exiforient"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/ultrahdr"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter handles JPEGs, including progressive scans and Ultra HDR pairs.
// The writer refuses to synchronize fields when extended XMP or opaque
// metadata prevents reliable updates.
type Adapter struct {
	// NewFieldStandard defaults to XMP for new fields and COM for new
	// comments. Explicit "XMP" and "EXIF" store a new comment as UserComment.
	// "EXIF" and "IPTC" apply native
	// field and character limits. Extended fields with no matching native
	// mapping use XMP. Existing copies keep their original standards.
	NewFieldStandard string
}

func (Adapter) Capabilities() metadata.Capabilities {
	c := metadata.Capabilities{Format: "jpeg", SupportedStandards: []string{"EXIF", "XMP", "IPTC", "COM", "ICC", "ISO 21496-1"}, SupportsRawMetadata: true, SupportsUnicode: true, CanRead: true, CanWriteICC: true, CanRewriteLosslessly: true, CanSanitize: true, Fields: packet.XMPAndIIMFields()}
	c.Fields[metadata.Comments] = metadata.FieldCapabilities{Read: true, Set: true, Remove: true, Add: true, Multiple: true}
	return c.Describe()
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	switch a.NewFieldStandard {
	case "", "XMP", "EXIF", "IPTC":
	default:
		return fmt.Errorf("%w: JPEG metadata standard %q", metadata.ErrUnsupported, a.NewFieldStandard)
	}
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	total, count := 0, 0
	for _, c := range p {
		count += 1 + len(c.Values)
		if count > maxSegments {
			return fmt.Errorf("%w: too many JPEG changes", metadata.ErrInvalidPatch)
		}
		for _, v := range c.Values {
			if len(v) > appPayloadLimit || total > maxNativeBytes-len(v) {
				return fmt.Errorf("%w: JPEG metadata size limit", metadata.ErrInvalidPatch)
			}
			total += len(v)
			if c.Field != metadata.Comments {
				if err := packet.ValidateXMPText(v); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (Adapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	data, err := streamio.ReadAll(ctx, r)
	if err != nil {
		return nil, err
	}
	d, err := parseJPEG(ctx, data)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "jpeg", Technical: &d.tech, Width: d.width, Height: d.height, Fields: metadata.Fields{}, Warnings: d.warnings}
	if profile, err := d.profile(); err != nil {
		m.Warnings = append(m.Warnings, err.Error())
	} else if profile != nil {
		m.Color = &metadata.ColorMetadata{ICCProfile: profile}
	}
	remaining := maxNativeBytes
	for _, s := range d.segments {
		if s.kind == "EXIF" && len(s.payload) >= 6 {
			packet := s.payload[6:]
			if thumb, start := exiforient.ThumbnailJPEG(packet); len(thumb) > 0 {
				if cfg, err := jpeg.DecodeConfig(bytes.NewReader(thumb)); err == nil {
					offset := int64(s.end - len(packet) + start)
					m.Previews = append(m.Previews, metadata.PreviewInfo{Type: metadata.PreviewThumbnail, Format: "jpeg", Source: "EXIF IFD1", Width: cfg.Width, Height: cfg.Height, Offset: &offset, Size: int64(len(thumb))})
				}
			}
		}
		remaining -= len(s.payload)
		name := s.kind
		if s.id != 0xfe {
			name = fmt.Sprintf("APP%d", s.id-0xe0)
		}
		m.Native = append(m.Native, metadata.NativeBlock{Standard: s.kind, Name: name, Data: bytes.Clone(s.payload)})
		if s.kind == "COM" {
			if utf8.Valid(s.payload) {
				m.Fields[metadata.Comments] = append(m.Fields[metadata.Comments], string(s.payload))
			} else {
				m.Warnings = append(m.Warnings, "JPEG COM encoding unknown; see native bytes")
			}
		}
	}
	m.FieldSources.Record("COM", "COM", m.Fields)
	for _, standard := range []string{"XMP", "IPTC", "EXIF"} {
		for i, s := range d.segments {
			if s.kind != standard {
				continue
			}
			m.FieldSources.RecordBlock(i, m.Native[i], s.fields)
			for _, field := range packet.FillMissing(m.Fields, s.fields) {
				m.Warnings = append(m.Warnings, fmt.Sprintf("conflicting %s in %s; see native segments", field, standard))
			}
		}
	}
	for i, s := range d.segments {
		if !s.jfif() {
			continue
		}
		b := s.payload
		m.Technical.FormatVersion = fmt.Sprintf("%d.%02d", b[5], b[6])
		x, y := binary.BigEndian.Uint16(b[8:]), binary.BigEndian.Uint16(b[10:])
		if x == 0 || y == 0 || b[7] > 2 {
			continue
		}
		// Never mix a partial EXIF/XMP declaration with JFIF axes or units.
		fallback := len(m.Fields[metadata.XResolution])+len(m.Fields[metadata.YResolution])+len(m.Fields[metadata.ResolutionUnit]) == 0
		if fallback {
			m.Technical.PixelAspectRatio = new(float64(y) / float64(x))
		}
		if b[7] != 0 {
			density := metadata.Fields{
				metadata.XResolution:    {strconv.Itoa(int(x))},
				metadata.YResolution:    {strconv.Itoa(int(y))},
				metadata.ResolutionUnit: {strconv.Itoa(int(b[7]) + 1)},
			}
			block := m.Native[i]
			block.Standard = "JFIF"
			m.FieldSources.RecordBlock(i, block, density)
			if fallback {
				maps.Copy(m.Fields, density)
			}
		}
		break
	}
	if gain, err := ultrahdr.Find(ctx, data); err != nil {
		m.Warnings = append(m.Warnings, err.Error())
	} else if gain != nil {
		m.Variant = "Ultra HDR"
		m.HDR = &metadata.HDRMetadata{IsHDR: new(true), GainMap: gain}
		for id, b := range exiforient.JPEGSegments(data[gain.Offset : gain.Offset+gain.Size]) {
			if id != 0xe1 && id != 0xe2 {
				continue
			}
			kind := kindOf(id, b)
			if kind != "XMP" && kind != "ISO 21496-1" {
				continue
			}
			if len(b) > remaining || len(m.Native) >= maxSegments {
				m.Warnings = append(m.Warnings, "JPEG: gain map metadata exceeds native block limit")
				break
			}
			remaining -= len(b)
			m.Native = append(m.Native, metadata.NativeBlock{Standard: kind, Name: fmt.Sprintf("APP%d", id-0xe0), Source: "GainMap", Data: bytes.Clone(b)})
		}
	}
	return m.WithDetails(), ctx.Err()
}

type replacement struct {
	start, end  int
	data        []byte
	markerDelta int
}

func encodeSegment(id byte, payload []byte) ([]byte, error) {
	if len(payload) > appPayloadLimit {
		return nil, fmt.Errorf("%w: JPEG segment exceeds 65533 bytes", metadata.ErrUnsupported)
	}
	out := make([]byte, 4, 4+len(payload))
	out[0], out[1] = 0xff, id
	binary.BigEndian.PutUint16(out[2:], uint16(len(payload)+2))
	return append(out, payload...), nil
}

// Existing COM bytes can use an unknown encoding. Append leaves them intact.
func (d *document) commentEdits(p metadata.Patch) ([]replacement, error) {
	var values []string
	reset := false
	for _, c := range p {
		if c.Field != metadata.Comments {
			continue
		}
		if c.Op != metadata.Add {
			reset = true
			values = nil
		}
		values = append(values, c.Values...)
	}
	var edits []replacement
	pos := d.insert
	for _, s := range d.segments {
		if s.kind != "COM" {
			continue
		}
		pos = s.end
		if reset {
			edits = append(edits, replacement{start: s.start, end: s.end, markerDelta: -1})
		}
	}
	var added []byte
	for _, v := range values {
		b, err := encodeSegment(0xfe, []byte(v))
		if err != nil {
			return nil, err
		}
		added = append(added, b...)
	}
	if len(added) > 0 {
		edits = append(edits, replacement{pos, pos, added, len(values)})
	}
	return edits, nil
}

func (d *document) plan(ctx context.Context, p metadata.Patch, standard string) ([]replacement, error) {
	// Existing comment storage controls routing. New comments use COM
	// unless a caller explicitly selects a standard with UserComment.
	preferCOM := standard == "" || standard == "IPTC"
	hasCOM := false
	// All existing copies receive the change. Route a previously absent field
	// to one existing or newly created segment in the chosen standard.
	if standard == "" {
		standard = "XMP"
	}
	targets := map[metadata.Field][]int{}
	preferred := -1
	firstXMP := -2
	photoshopSegments := 0
	var opaque bool
	for i, s := range d.segments {
		hasCOM = hasCOM || s.kind == "COM"
		if s.kind == "XMP" && firstXMP < 0 {
			firstXMP = i
		}
		if s.kind == standard && preferred < 0 {
			preferred = i
		}
		if s.kind == "IPTC" {
			photoshopSegments++
		}
		opaque = opaque || s.opaque
		for f := range s.fields {
			targets[f] = append(targets[f], i)
		}
	}
	var edits []replacement
	var err error
	useCOM := hasCOM || preferCOM && len(targets[metadata.Comments]) == 0
	if useCOM {
		edits, err = d.commentEdits(p)
		if err != nil {
			return nil, err
		}
	}
	bySegment := map[int]metadata.Patch{}
	work := 0
	for _, ch := range p {
		if d.extended || opaque {
			return nil, fmt.Errorf("%w: cannot synchronize opaque JPEG metadata", metadata.ErrUnsupported)
		}
		indices := targets[ch.Field]
		if len(indices) == 0 && ch.Op == metadata.Set {
			indices = targets[packet.IPTCCompanion(ch.Field)]
			if len(indices) > 0 {
				targets[ch.Field] = indices
			}
		}
		if ch.Field == metadata.Comments {
			if useCOM && len(indices) == 0 {
				continue
			}
			if ch.Op == metadata.Add || len(ch.Values) > 1 {
				return nil, fmt.Errorf("%w: EXIF and XMP UserComment accept one value", metadata.ErrUnsupported)
			}
		}
		if len(indices) == 0 {
			if ch.Op == metadata.Remove {
				continue
			}
			dest := preferred
			if metadata.ExtendedField(ch.Field) && (standard == "IPTC" && !packet.SupportsIIMField(ch.Field) || standard == "EXIF" && !packet.SupportsEXIFField(ch.Field)) {
				dest = firstXMP
			}
			indices = []int{dest}
			targets[ch.Field] = indices
		}
		work += len(indices)
		if work > maxSegments {
			return nil, fmt.Errorf("%w: too many JPEG metadata edits", metadata.ErrInvalidPatch)
		}
		for _, i := range indices {
			bySegment[i] = append(bySegment[i], ch)
		}
	}
	allocated := 0
	// Emit a new native packet before a new XMP packet at the same offset.
	indices := slices.Sorted(maps.Keys(bySegment))
	for _, i := range slices.Backward(indices) {
		changes := bySegment[i]
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s := segment{start: d.insert, end: d.insert, id: 0xe1, kind: standard}
		if i == -2 {
			s.kind = "XMP"
		}
		if s.kind == "IPTC" {
			s.id = 0xed
		}
		if i >= 0 {
			s = d.segments[i]
		}
		var b []byte
		switch s.kind {
		case "EXIF":
			b, err = rewriteEXIF(s.payload, changes)
		case "IPTC":
			if photoshopSegments > 1 {
				return nil, fmt.Errorf("%w: Photoshop resources spread across APP13 segments", metadata.ErrUnsupported)
			}
			b, err = rewriteIPTC(s.payload, changes)
		case "XMP":
			var packet []byte
			if i >= 0 {
				packet = s.payload[len(xmpHeader):]
			}
			if i < 0 {
				// Changes that cancel each other need no new segment.
				f, e := (Adapter{}).Capabilities().Apply(nil, changes)
				if e != nil {
					return nil, e
				}
				if len(f) == 0 {
					continue
				}
			}
			b, err = rewriteXMP(packet, changes)
			if err == nil && s.gainXMP() && !ultrahdr.SameDeclarations(packet, b) {
				return nil, unsafePair
			}
			if err == nil {
				b = append([]byte(xmpHeader), b...)
			}
		}
		if err != nil {
			return nil, err
		}
		if bytes.Equal(s.payload, b) {
			continue
		}
		allocated += len(b) + 4
		if allocated > maxNativeBytes+4*maxSegments {
			return nil, fmt.Errorf("%w: JPEG metadata exceeds rewrite budget", metadata.ErrUnsupported)
		}
		b, err = encodeSegment(s.id, b)
		if err != nil {
			return nil, err
		}
		repl := replacement{start: s.start, end: s.end, data: b}
		if i < 0 {
			repl.markerDelta = 1
		}
		edits = append(edits, repl)
	}
	return edits, nil
}

func (s segment) jfif() bool {
	return s.id == 0xe0 && len(s.payload) >= 14 && bytes.HasPrefix(s.payload, []byte("JFIF\x00"))
}

// Keep an existing APP0 declaration in sync with complete resolution edits.
// JFIF has no absent density pair. Unit zero preserves just the aspect ratio.
func (d *document) updateJFIF(p metadata.Patch) error {
	var x, y, unit metadata.Change
	for _, c := range p {
		switch c.Field {
		case metadata.XResolution:
			x = c
		case metadata.YResolution:
			y = c
		case metadata.ResolutionUnit:
			unit = c
		}
	}
	if unit.Op == "" || x.Op != unit.Op || y.Op != unit.Op {
		return nil
	}
	for _, s := range d.segments {
		if !s.jfif() {
			continue
		}
		b := s.payload
		if unit.Op == metadata.Remove {
			b[7] = 0
			continue
		}
		a, _ := metadata.Number(x.Values[0])
		v, _ := metadata.Number(y.Values[0])
		u, _ := strconv.Atoi(unit.Values[0])
		if a != math.Trunc(a) || v != math.Trunc(v) || a > 65535 || v > 65535 {
			return fmt.Errorf("%w: JFIF requires integer densities in 1..65535", metadata.ErrUnsupported)
		}
		b[7] = byte(u - 1)
		binary.BigEndian.PutUint16(b[8:], uint16(a))
		binary.BigEndian.PutUint16(b[10:], uint16(v))
	}
	return nil
}

func (a Adapter) Rewrite(ctx context.Context, r io.Reader, w io.Writer, p metadata.Patch) error {
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, r)
	if err != nil {
		return err
	}
	d, err := parseJPEG(ctx, data)
	if err != nil {
		return err
	}
	if len(p) == 0 {
		return streamio.Write(ctx, w, data)
	}
	if err := d.updateJFIF(p); err != nil {
		return err
	}
	edits, err := d.plan(ctx, p, a.NewFieldStandard)
	if err != nil {
		return err
	}
	return d.writeJPEG(ctx, w, data, edits)
}

func (d *document) writeJPEG(ctx context.Context, w io.Writer, data []byte, edits []replacement) error {
	if d.multiPicture {
		return d.writeUltraHDR(ctx, w, data, edits, 0)
	}
	return d.writeEdits(ctx, w, data, edits)
}

func (d *document) writeEdits(ctx context.Context, w io.Writer, data []byte, edits []replacement) error {
	if err := d.checkEdits(len(data), edits); err != nil {
		return err
	}
	return writeEdits(ctx, w, data, edits)
}

func (d *document) checkEdits(length int, edits []replacement) error {
	size := int64(length)
	native := int64(0)
	count := d.markerCount
	for _, s := range d.segments {
		native += int64(len(s.payload))
	}
	for _, e := range edits {
		delta := int64(len(e.data)) - int64(e.end-e.start)
		size += delta
		native += delta - int64(4*e.markerDelta)
		count += e.markerDelta
	}
	if size > imagelimit.MaxBytes || native > maxNativeBytes || count > maxSegments {
		return fmt.Errorf("%w: JPEG output exceeds size limit", metadata.ErrUnsupported)
	}
	return nil
}

func writeEdits(ctx context.Context, w io.Writer, data []byte, edits []replacement) error {
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].start == edits[j].start {
			return edits[i].end < edits[j].end
		}
		return edits[i].start < edits[j].start
	})
	pos := 0
	for _, e := range edits {
		if err := streamio.Write(ctx, w, data[pos:e.start]); err != nil {
			return err
		}
		if err := streamio.Write(ctx, w, e.data); err != nil {
			return err
		}
		pos = e.end
	}
	return streamio.Write(ctx, w, data[pos:])
}

const profileID = "ICC_PROFILE\x00"

func (s segment) isICC() bool { return s.id == 0xe2 && bytes.HasPrefix(s.payload, []byte(profileID)) }

// APP2 segments may be out of order. Never expose a partial profile.
func (d *document) profile() ([]byte, error) {
	var parts [][]byte
	for _, s := range d.segments {
		if !s.isICC() {
			continue
		}
		if len(s.payload) <= 14 {
			return nil, fmt.Errorf("JPEG: truncated ICC segment")
		}
		index, n := int(s.payload[12])-1, int(s.payload[13])
		if parts == nil {
			parts = make([][]byte, n)
		}
		if len(parts) != n || index < 0 || index >= n || parts[index] != nil {
			return nil, fmt.Errorf("JPEG: inconsistent ICC sequence")
		}
		parts[index] = s.payload[14:]
	}
	if parts == nil {
		return nil, nil
	}
	for _, part := range parts {
		if part == nil {
			return nil, fmt.Errorf("JPEG: incomplete ICC profile")
		}
	}
	return bytes.Join(parts, nil), nil
}

func (Adapter) RewriteICC(ctx context.Context, r io.Reader, w io.Writer, profile []byte) error {
	data, err := streamio.ReadAll(ctx, r)
	if err != nil {
		return err
	}
	d, err := parseJPEG(ctx, data)
	if err != nil {
		return err
	}
	edits, err := d.iccEdits(profile)
	if err != nil {
		return err
	}
	return d.writeJPEG(ctx, w, data, edits)
}

func (d *document) iccEdits(profile []byte) ([]replacement, error) {
	var edits []replacement
	for _, s := range d.segments {
		if s.isICC() {
			edits = append(edits, replacement{start: s.start, end: s.end, markerDelta: -1})
		}
	}
	if profile != nil {
		if err := metadata.ValidateICCProfile(profile, d.tech.ColorModel); err != nil {
			return nil, err
		}
		const limit = appPayloadLimit - 14
		n := (len(profile) + limit - 1) / limit
		if n > 255 {
			return nil, fmt.Errorf("%w: JPEG requires too many ICC segments", metadata.ErrUnsupported)
		}
		for i := range n {
			payload := append([]byte(profileID), byte(i+1), byte(n))
			payload = append(payload, profile[i*limit:min((i+1)*limit, len(profile))]...)
			b, err := encodeSegment(0xe2, payload)
			if err != nil {
				return nil, err
			}
			edits = append(edits, replacement{d.insert, d.insert, b, 1})
		}
	}
	return edits, nil
}
