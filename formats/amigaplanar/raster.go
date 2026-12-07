package amigaplanar

import (
	"image/color"
	"math/bits"
)

// Chunk borrows a preserved IFF section. IDs are four raw bytes, not file paths.
type Chunk struct {
	ID   string
	Data []byte
}

// Raster borrows ordered palette registers, explicit row-major indices and an
// optional mask (zero transparent, any nonzero opaque). Palette alpha is not a
// stored RGB register. Planes0 derives depth; EHB always uses six planes. No input
// slice is modified or retained after a synchronous encoder call completes.
type Raster struct {
	Width, Height    int
	Indices, Mask    []byte
	Palette          []color.NRGBA
	Planes           int
	CAMG             uint32
	TransparentColor uint16
	Preserved        []Chunk
}

// Validate checks all sizes, palette precision/roles, indices and explicit depth
// before row buffers or output are allocated. It does not compact the palette.
func Validate(r Raster, p Profile) (Mode, error) {
	m, e := ResolveProfile(p)
	if e != nil {
		return Mode{}, e
	}
	if r.Width < 1 || r.Height < 1 || r.Width > 16384 || r.Height > 16384 || int64(r.Width)*int64(r.Height) > MaxPixels {
		return Mode{}, invalid("invalid or oversized geometry")
	}
	pixels := r.Width * r.Height
	if len(r.Indices) != pixels || len(r.Mask) != 0 && len(r.Mask) != pixels {
		return Mode{}, invalid("indices/mask do not match geometry")
	}
	ehb := m.ModeID == "ocs-ehb"
	count := len(r.Palette)
	if count == 0 || count > m.StoredColors && !(ehb && count == 64) {
		return Mode{}, invalid("palette exceeds stored register capacity")
	}
	base := count
	if ehb {
		base = min(32, count)
	}
	grid := byte(255 / ((1 << m.ComponentBits) - 1))
	for _, c := range r.Palette[:base] {
		if c.R%grid != 0 || c.G%grid != 0 || c.B%grid != 0 {
			return Mode{}, invalid("stored RGB color is outside hardware component grid")
		}
	}
	if ehb && count == 64 {
		for i, c := range r.Palette[32:] {
			b := r.Palette[i]
			if c.R != b.R>>1 || c.G != b.G>>1 || c.B != b.B>>1 {
				return Mode{}, invalid("EHB derived register differs from half-bright base")
			}
		}
	}
	highest := 0
	for _, index := range r.Indices {
		n := int(index)
		highest = max(highest, n)
		valid := n < count
		if ehb {
			valid = n < base || n >= 32 && n-32 < base
		}
		if n >= m.MaxColors || !valid {
			return Mode{}, invalid("pixel index has no stored palette register")
		}
	}
	required := max(1, bits.Len(uint(max(2, count, highest+1)-1)))
	m.Planes = r.Planes
	if ehb {
		if m.Planes != 0 && m.Planes != 6 {
			return Mode{}, invalid("EHB requires six planes")
		}
		m.Planes = 6
	} else if m.Planes == 0 {
		m.Planes = required
	}
	if m.Planes < required || m.Planes > m.MaxPlanes {
		return Mode{}, invalid("plane count does not fit palette and mode")
	}
	for _, v := range r.Mask {
		if v == 0 {
			m.HasMask = true
			break
		}
	}
	m.RowBytes = ((r.Width + 15) / 16) * 2
	stored := m.Planes
	if m.HasMask {
		stored++
	}
	m.EncodedBytes = int64(m.RowBytes) * int64(stored) * int64(r.Height)
	if m.EncodedBytes > MaxBytes {
		return Mode{}, invalid("planar output exceeds 64MiB")
	}
	if len(r.Preserved) > MaxPreservedChunks {
		return Mode{}, invalid("too many preserved sections")
	}
	var sectionBytes int64
	for _, section := range r.Preserved {
		if len(section.ID) != 4 {
			return Mode{}, invalid("IFF section ID must have four bytes")
		}
		switch section.ID {
		case "BMHD", "CMAP", "CAMG", "BODY", "FORM", "ANHD", "DLTA", "ABIT":
			return Mode{}, invalid("preserved section conflicts with static ILBM structure")
		}
		sectionBytes += 8 + int64(len(section.Data)) + int64(len(section.Data)%2)
		if sectionBytes > MaxBytes {
			return Mode{}, invalid("preserved sections exceed 64MiB")
		}
	}
	return m, nil
}
