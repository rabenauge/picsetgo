package packet

import (
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/rabenauge/picsetgo/metadata"
)

const (
	tiffNS                     = "http://ns.adobe.com/tiff/1.0/"
	exifNS                     = "http://ns.adobe.com/exif/1.0/"
	exifEXNS                   = "http://cipa.jp/exif/1.0/"
	auxNS                      = "http://ns.adobe.com/exif/1.0/aux/"
	rightsNS                   = "http://ns.adobe.com/xap/1.0/rights/"
	ccNS                       = "http://creativecommons.org/ns#"
	altitudeRef metadata.Field = "_altitudeRef"
)

var prefixes = map[string]string{photoshopNS: "photoshop", iptcNS: "Iptc4xmpCore", mediaNS: "xmpMM", picsetgoNS: "picsetgo",
	dcNS: "dc", xmpNS: "xmp", tiffNS: "tiff", exifNS: "exif", exifEXNS: "exifEX", auxNS: "aux", rightsNS: "xmpRights", ccNS: "cc"}

// Adobe applications also use the older auxiliary namespace.
func (t propertyType) matches(n xml.Name) bool {
	if n == t.name {
		return true
	}
	if t.field == metadata.Source && n.Space == dcNS && n.Local == "source" {
		return true
	}
	if n.Space != auxNS {
		return false
	}
	switch t.field {
	case metadata.CameraSerial:
		return n.Local == "SerialNumber"
	case metadata.LensSerial:
		return n.Local == "LensSerialNumber"
	case metadata.LensModel:
		return n.Local == "Lens"
	}
	return false
}

func decimal(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }

func coordinate(s string, lat bool) (string, bool) {
	if len(s) < 2 {
		return "", false
	}
	suffix := s[len(s)-1]
	if lat && suffix != 'N' && suffix != 'S' || !lat && suffix != 'E' && suffix != 'W' {
		return "", false
	}
	parts := strings.Split(s[:len(s)-1], ",")
	if len(parts) < 2 || len(parts) > 3 {
		return "", false
	}
	var value float64
	for i, v := range parts {
		n, ok := metadata.Number(strings.TrimSpace(v))
		if !ok || n < 0 || i > 0 && n >= 60 {
			return "", false
		}
		value += n / []float64{1, 60, 3600}[i]
	}
	if suffix == 'S' || suffix == 'W' {
		value = -value
	}
	return decimal(math.Round(value*1e10) / 1e10), true
}

func parseFlash(n *xmlNode) ([]string, *xmlNode, bool) {
	if len(n.children) == 1 && n.children[0].Name == (xml.Name{Space: rdfNS, Local: "Description"}) {
		n = n.children[0]
	}
	bits := 0
	seen := false
	add := func(name xml.Name, v string) bool {
		if name.Space != exifNS {
			return name.Space == "xmlns" || name.Space == rdfNS
		}
		seen = true
		switch name.Local {
		case "Fired", "Function", "RedEyeMode":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return false
			}
			if b {
				bits |= map[string]int{"Fired": 1, "Function": 32, "RedEyeMode": 64}[name.Local]
			}
		case "Return", "Mode":
			i, err := strconv.Atoi(v)
			if err != nil || i < 0 || i > 3 {
				return false
			}
			if name.Local == "Return" {
				bits |= i << 1
			} else {
				bits |= i << 3
			}
		default:
			return false
		}
		return true
	}
	for _, a := range n.Attr {
		if !add(a.Name, a.Value) {
			return nil, nil, false
		}
	}
	for _, ch := range n.children {
		if !add(ch.Name, strings.TrimSpace(ch.text.String())) {
			return nil, nil, false
		}
	}
	return []string{strconv.Itoa(bits)}, nil, seen
}

func renderFlash(bits string) string {
	v, _ := strconv.Atoi(bits)
	boolean := func(mask int) string {
		if v&mask != 0 {
			return "True"
		}
		return "False"
	}
	return fmt.Sprintf(`<exif:Flash xmlns:exif="%s" xmlns:rdf="%s" rdf:parseType="Resource"><exif:Fired>%s</exif:Fired><exif:Return>%d</exif:Return><exif:Mode>%d</exif:Mode><exif:Function>%s</exif:Function><exif:RedEyeMode>%s</exif:RedEyeMode></exif:Flash>`, exifNS, rdfNS, boolean(1), v>>1&3, v>>3&3, boolean(32), boolean(64))
}

func normalizeXMP(f metadata.Fields) {
	if v := f[metadata.DateCreated]; len(v) == 1 {
		if t, err := time.Parse(time.RFC3339, v[0]); err == nil && t.Nanosecond() == 0 {
			v[0] = t.Format("2006-01-02")
			f[metadata.TimeCreated] = []string{t.Format("15:04:05-07:00")}
		}
	}
	for _, key := range []metadata.Field{metadata.GPSLatitude, metadata.GPSLongitude} {
		if v := f[key]; len(v) == 1 {
			if x, ok := coordinate(v[0], key == metadata.GPSLatitude); ok {
				v[0] = x
			}
		}
	}
	if v := f[metadata.GPSAltitude]; len(v) == 1 {
		if x, ok := metadata.Number(v[0]); ok {
			if ref := f[altitudeRef]; len(ref) > 0 && ref[0] == "1" {
				x = -x
			}
			v[0] = decimal(x)
		}
	}
	delete(f, altitudeRef)
	for _, group := range xmpClocks {
		v := f[group.clock]
		if len(v) != 1 {
			continue
		}
		t, err := time.Parse(time.RFC3339, v[0])
		if err == nil {
			if group.clock == metadata.DigitizedAt {
				continue
			}
			f[group.zone] = []string{t.Format("-07:00")}
		} else {
			t, err = time.Parse("2006-01-02T15:04:05", v[0])
		}
		if err == nil {
			if frac := fractionDigits(v[0]); frac != "" {
				f[group.frac] = []string{frac}
			}
			v[0] = t.Format("2006:01:02 15:04:05")
		}
	}
	if v := f[metadata.GPSTimeStamp]; len(v) == 1 {
		if t, err := time.Parse(time.RFC3339, v[0]); err == nil {
			f[metadata.GPSDateStamp] = []string{t.UTC().Format("2006:01:02")}
			v[0] = t.UTC().Format("15:04:05.999999999")
		}
	}
	if v := f[metadata.ExposureCompensation]; len(v) == 1 {
		if n, q, err := photoRational(metadata.ExposureCompensation, v[0]); err == nil {
			v[0] = signedFraction(n, q)
		}
	}
	if v := f[metadata.FocusDistance]; len(v) == 1 {
		n, _, err := rational(v[0], math.MaxUint32)
		if err == nil && n == math.MaxUint32 {
			v[0] = "infinity"
		} else if err == nil && n == 0 {
			delete(f, metadata.FocusDistance)
		}
	}
	if v := f[metadata.FocalLength35mm]; len(v) == 1 && v[0] == "0" {
		delete(f, metadata.FocalLength35mm)
	}
	for _, key := range []metadata.Field{metadata.FocusDistance, metadata.FocalPlaneXResolution, metadata.FocalPlaneYResolution, metadata.GPSDirection, metadata.GPSSpeed, metadata.DigitalZoomRatio, metadata.FocalLength, metadata.XResolution, metadata.YResolution, metadata.FNumber} {
		if v := f[key]; len(v) == 1 {
			if x, ok := metadata.Number(v[0]); ok {
				v[0] = decimal(x)
			}
		}
	}
}

// Map paired EXIF values to their XMP representation before editing XML.
func xmpChanges(data []byte, p metadata.Patch, limit int) (metadata.Patch, error) {
	var result metadata.Patch
	var touched [len(xmpClocks)]bool
	var gps, created bool
changes:
	for _, c := range p {
		if c.Field == metadata.DateCreated || c.Field == metadata.TimeCreated {
			created = true
			continue
		}
		if c.Field == metadata.GPSDateStamp || c.Field == metadata.GPSTimeStamp {
			gps = true
			continue
		}
		for i, g := range xmpClocks {
			if c.Field == g.clock || c.Field == g.zone || c.Field == g.frac {
				touched[i] = true
				continue changes
			}
		}
		if c.Field == metadata.GPSAltitude {
			ref := metadata.Change{Field: altitudeRef, Op: c.Op}
			if c.Op != metadata.Remove {
				v, _ := metadata.Number(c.Values[0])
				ref.Values = []string{"0"}
				if v < 0 {
					ref.Values[0] = "1"
				}
				c.Values = []string{decimal(math.Abs(v))}
			}
			result = append(result, ref)
		}
		if c.Op != metadata.Remove {
			switch c.Field {
			case metadata.GPSLatitude, metadata.GPSLongitude:
				v, _ := metadata.Number(c.Values[0])
				dir := "NS"
				if c.Field == metadata.GPSLongitude {
					dir = "EW"
				}
				i := 0
				if v < 0 {
					i = 1
				}
				whole, part := math.Modf(math.Abs(v))
				c.Values = []string{fmt.Sprintf("%d,%s%c", int(whole), decimal(part*60), dir[i])}
			case metadata.ExposureCompensation, metadata.FocusDistance, metadata.FocalPlaneXResolution, metadata.FocalPlaneYResolution, metadata.FNumber, metadata.FocalLength, metadata.ExposureTime, metadata.GPSDirection, metadata.GPSSpeed, metadata.DigitalZoomRatio, metadata.XResolution, metadata.YResolution, metadata.GPSAltitude:
				n, q, err := photoRational(c.Field, c.Values[0])
				if err != nil {
					return nil, err
				}
				if c.Field == metadata.ExposureCompensation {
					c.Values = []string{fmt.Sprintf("%d/%d", int32(n), q)}
				} else {
					c.Values = []string{fmt.Sprintf("%d/%d", n, q)}
				}
			}
		}
		result = append(result, c)
	}
	if gps || created || touched != [len(xmpClocks)]bool{} {
		current, err := ParseXMP(data, limit)
		if err != nil {
			return nil, err
		}
		next, err := xmpCapabilities.Apply(current, p)
		if err != nil {
			return nil, err
		}
		emit := func(f metadata.Field, v string) {
			ch := metadata.Change{Field: f, Op: metadata.Remove}
			if v != "" {
				ch.Op = metadata.Set
				ch.Values = []string{v}
			}
			result = append(result, ch)
		}
		first := func(f metadata.Field) string {
			if len(next[f]) > 0 {
				return next[f][0]
			}
			return ""
		}
		if created {
			date, clock := first(metadata.DateCreated), first(metadata.TimeCreated)
			if date != "" && clock != "" {
				if _, err := time.Parse("2006-01-02", date); err != nil {
					return nil, fmt.Errorf("%w: partial IPTC creation date", metadata.ErrUnsupported)
				}
				date += "T" + clock
				clock = ""
			}
			emit(metadata.DateCreated, date)
			emit(metadata.TimeCreated, clock)
		}
		if gps {
			date, clock := first(metadata.GPSDateStamp), first(metadata.GPSTimeStamp)
			if date != "" && clock != "" {
				if _, err := time.Parse("2006:01:02", date); err != nil {
					return nil, fmt.Errorf("%w: partial GPS date", metadata.ErrUnsupported)
				}
				clock = strings.ReplaceAll(date, ":", "-") + "T" + clock + "Z"
				date = ""
			}
			emit(metadata.GPSDateStamp, date)
			emit(metadata.GPSTimeStamp, clock)
		}
		for i, g := range xmpClocks {
			if !touched[i] {
				continue
			}
			at, zone, frac := first(g.clock), first(g.zone), first(g.frac)
			if at != "" {
				if g.clock == metadata.DigitizedAt && len(at) > 19 {
					// RFC 3339 already carries its own precision and offset.
					if _, err := time.Parse(time.RFC3339, at); err != nil {
						return nil, fmt.Errorf("%w: partial XMP date", metadata.ErrUnsupported)
					}
				} else {
					if len(at) != 19 || at[4] != ':' || at[7] != ':' || at[10] != ' ' {
						return nil, fmt.Errorf("%w: partial XMP date", metadata.ErrUnsupported)
					}
					at = xmpDate(at)
					if frac != "" {
						at += "." + frac
						frac = ""
					}
					if g.clock != metadata.DigitizedAt {
						at += zone
						zone = ""
					}
				}
			}
			emit(g.clock, at)
			emit(g.zone, zone)
			emit(g.frac, frac)
		}
	}
	return result, nil
}

var xmpClocks = [...]struct{ clock, zone, frac metadata.Field }{
	{metadata.DateTimeOriginal, metadata.OffsetTimeOriginal, metadata.SubSecTimeOriginal},
	{metadata.ModifiedAt, metadata.OffsetTime, metadata.SubSecTime},
	{metadata.DigitizedAt, metadata.OffsetTimeDigitized, metadata.SubSecTimeDigitized},
}

// Keep leading and trailing zeros, including precision beyond nanoseconds.
func fractionDigits(stamp string) string {
	if len(stamp) <= 20 || stamp[19] != '.' && stamp[19] != ',' {
		return ""
	}
	frac := stamp[20:]
	if i := strings.IndexAny(frac, "Z+-"); i >= 0 {
		return frac[:i]
	}
	return frac
}

func xmpDate(v string) string { return strings.ReplaceAll(v[:10], ":", "-") + "T" + v[11:] }
