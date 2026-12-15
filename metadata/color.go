package metadata

// Chromaticity is a CIE 1931 xy coordinate.
type Chromaticity struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Chromaticities struct {
	Red   Chromaticity `json:"red"`
	Green Chromaticity `json:"green"`
	Blue  Chromaticity `json:"blue"`
}

// CICP retains the coding-independent identifiers, including unknown codes.
type CICP struct {
	Primaries uint16 `json:"primaries"`
	Transfer  uint16 `json:"transfer"`
	Matrix    uint16 `json:"matrix"`
	FullRange bool   `json:"fullRange"`
}

// ColorMetadata describes the encoded colors. RenderingIntent uses ICC
// numbering (0 perceptual, 1 relative, 2 saturation, 3 absolute).
type ColorMetadata struct {
	ICCProfile       []byte          `json:"iccProfile,omitempty"`
	ICCProfileName   string          `json:"iccProfileName,omitempty"`
	ICCColorSpace    string          `json:"iccColorSpace,omitempty"`
	RenderingIntent  *uint32         `json:"renderingIntent,omitempty"`
	ColorPrimaries   string          `json:"colorPrimaries,omitempty"`
	WhitePoint       *Chromaticity   `json:"whitePoint,omitempty"`
	Chromaticities   *Chromaticities `json:"chromaticities,omitempty"`
	Gamma            *float64        `json:"gamma,omitempty"`
	TransferFunction string          `json:"transferFunction,omitempty"`
	CICP             *CICP           `json:"cicp,omitempty"`
}

// SetCICP records a container declaration, which takes precedence over
// fallback gamma and chromaticities.
func (c *ColorMetadata) SetCICP(v CICP) {
	c.CICP = &v
	c.SetEncoding(v.Primaries, v.Transfer)
}

// SetEncoding maps standard primaries and transfer codes without implying
// that the source also supplied a CICP matrix or range flag.
func (c *ColorMetadata) SetEncoding(primaries, transfer uint16) {
	c.TransferFunction = map[uint16]string{1: "BT.709", 4: "Gamma 2.2", 5: "Gamma 2.8", 6: "BT.601", 7: "SMPTE 240M", 8: "Linear", 13: "sRGB", 14: "BT.2020 (10-bit)", 15: "BT.2020 (12-bit)", 16: "PQ", 17: "SMPTE ST 428", 18: "HLG"}[transfer]
	c.setPrimaries(primaries)
}

func (c *ColorMetadata) setPrimaries(code uint16) {
	white := Chromaticity{0.3127, 0.3290}
	switch code {
	case 1:
		c.ColorPrimaries = "BT.709"
		c.Chromaticities = &Chromaticities{Chromaticity{0.64, 0.33}, Chromaticity{0.30, 0.60}, Chromaticity{0.15, 0.06}}
	case 9:
		c.ColorPrimaries = "BT.2020"
		c.Chromaticities = &Chromaticities{Chromaticity{0.708, 0.292}, Chromaticity{0.170, 0.797}, Chromaticity{0.131, 0.046}}
	case 11, 12:
		c.ColorPrimaries = "Display P3"
		if code == 11 {
			c.ColorPrimaries = "DCI-P3"
			white = Chromaticity{0.314, 0.351}
		}
		c.Chromaticities = &Chromaticities{Chromaticity{0.68, 0.32}, Chromaticity{0.265, 0.69}, Chromaticity{0.15, 0.06}}
	default:
		return
	}
	c.WhitePoint = &white
}

func (m *Metadata) colorDetails() {
	c := m.Color
	if c == nil {
		c = &ColorMetadata{}
	}
	if c.ICCProfile == nil {
		for _, b := range m.Native {
			if b.Standard == "ICC" && b.Frame == nil {
				c.ICCProfile = b.Data
				break
			}
		}
	}
	if len(c.ICCProfile) > 0 && c.ICCColorSpace == "" {
		c.describeICC()
	}
	if t := m.Technical; t != nil && t.Gamma != nil {
		c.Gamma = t.Gamma
	}
	if c.CICP == nil && len(c.ICCProfile) == 0 {
		if c.TransferFunction == "" && ((m.Technical != nil && m.Technical.ColorSpace == 1) || (m.Texture != nil && m.Texture.SRGB)) {
			c.TransferFunction = "sRGB"
			if c.Chromaticities == nil {
				c.setPrimaries(1)
			}
		} else if c.TransferFunction == "" && c.Gamma != nil {
			c.TransferFunction = "Gamma"
			if *c.Gamma == 1 {
				c.TransferFunction = "Linear"
			}
		}
	}
	if c.ICCProfile != nil || c.Gamma != nil || c.TransferFunction != "" {
		m.Color = c
	}
}

// SetChromaticities accepts the red, green, blue and white xy pairs.
func (c *ColorMetadata) SetChromaticities(xy [8]float64) {
	c.Chromaticities = &Chromaticities{Chromaticity{xy[0], xy[1]}, Chromaticity{xy[2], xy[3]}, Chromaticity{xy[4], xy[5]}}
	c.WhitePoint = &Chromaticity{xy[6], xy[7]}
}
