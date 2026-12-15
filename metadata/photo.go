package metadata

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Photo fields use decimal degrees, meters, millimeters and seconds.
// Camera settings, orientation, color space and resolution units use EXIF codes.
const (
	CameraMake               Field = "cameraMake"
	CameraModel              Field = "cameraModel"
	CameraSerial             Field = "cameraSerial"
	LensMake                 Field = "lensMake"
	LensModel                Field = "lensModel"
	LensSerial               Field = "lensSerial"
	ISO                      Field = "iso"
	FNumber                  Field = "fNumber"
	ExposureTime             Field = "exposureTime"
	FocalLength              Field = "focalLength"
	WhiteBalance             Field = "whiteBalance"
	ExposureProgram          Field = "exposureProgram"
	MeteringMode             Field = "meteringMode"
	FocalLength35mm          Field = "focalLength35mm"
	ExposureCompensation     Field = "exposureCompensation"
	FocusDistance            Field = "focusDistance"
	FocalPlaneXResolution    Field = "focalPlaneXResolution"
	FocalPlaneYResolution    Field = "focalPlaneYResolution"
	FocalPlaneResolutionUnit Field = "focalPlaneResolutionUnit"
	Country                  Field = "country"
	Region                   Field = "region"
	City                     Field = "city"
	LocationDescription      Field = "locationDescription"
	Flash                    Field = "flash"
	DateTimeOriginal         Field = "dateTimeOriginal"
	OffsetTimeOriginal       Field = "offsetTimeOriginal"
	ModifiedAt               Field = "modifiedAt"
	GPSLatitude              Field = "gpsLatitude"
	GPSLongitude             Field = "gpsLongitude"
	GPSAltitude              Field = "gpsAltitude"
	GPSDirection             Field = "gpsDirection"
	GPSDirectionRef          Field = "gpsDirectionRef"
	Orientation              Field = "orientation"
	XResolution              Field = "xResolution"
	YResolution              Field = "yResolution"
	ResolutionUnit           Field = "resolutionUnit"
	ColorSpace               Field = "colorSpace"
	RightsHolder             Field = "rightsHolder"
	License                  Field = "license"
	LicenseURL               Field = "licenseURL"
	RightsUsageTerms         Field = "rightsUsageTerms"
)

// LocationMetadata groups the named place associated with a photograph.
type LocationMetadata struct {
	Country     string `json:"country,omitempty"`
	Region      string `json:"region,omitempty"`
	City        string `json:"city,omitempty"`
	Description string `json:"description,omitempty"`
}

// GPSMetadata uses pointers so that an equatorial coordinate or sea level
// is distinguishable from an absent value.
type GPSMetadata struct {
	Latitude     *float64 `json:"latitude,omitempty"`
	Longitude    *float64 `json:"longitude,omitempty"`
	Altitude     *float64 `json:"altitude,omitempty"`
	Direction    *float64 `json:"direction,omitempty"`
	DirectionRef string   `json:"directionRef,omitempty"`
}

// RightsMetadata groups copyright notices, rights holders and licensing
// information. License identifies the license resource. LicenseURL links
// to a rights statement and UsageTerms holds the default-language terms.
type RightsMetadata struct {
	Copyright  []string `json:"copyright,omitempty"`
	Holders    []string `json:"holders,omitempty"`
	License    string   `json:"license,omitempty"`
	LicenseURL string   `json:"licenseURL,omitempty"`
	UsageTerms string   `json:"usageTerms,omitempty"`
}

func rightsField(f Field) bool {
	switch f {
	case Copyright, RightsHolder, License, LicenseURL, RightsUsageTerms:
		return true
	}
	return false
}

var rawCameraKeys = []Field{
	CameraMake, CameraModel, CameraSerial, LensMake, LensModel, LensSerial, Flash, ModifiedAt,
	Orientation, ColorSpace, ResolutionUnit, XResolution, YResolution, ISO, FNumber, FocalLength,
	ExposureTime, DateTimeOriginal, OffsetTimeOriginal, WhiteBalance, ExposureProgram, MeteringMode,
	FocalLength35mm, ExposureCompensation, FocusDistance, FocalPlaneXResolution, FocalPlaneYResolution,
	FocalPlaneResolutionUnit, ImageID, GPSLatitude, GPSLongitude, GPSAltitude, Country, Region, City, LocationDescription,
}

// PhotoField identifies the extended capture, GPS, location, image and rights fields.
func PhotoField(f Field) bool {
	return slices.Contains(rawCameraKeys, f) || f == GPSDirection || f == GPSDirectionRef || f != Copyright && rightsField(f)
}

// exposureBias handles the signed numerator of an EXIF SRATIONAL.
func exposureBias(s string) (float64, bool) {
	if strings.HasPrefix(s, "-") && strings.Contains(s, "/") {
		v, ok := Number(s[1:])
		return -v, ok
	}
	return Number(s)
}

// Number accepts a finite decimal value or a fraction of unsigned integers.
func Number(s string) (float64, bool) {
	if a, b, ok := strings.Cut(s, "/"); ok {
		n, e1 := strconv.ParseUint(a, 10, 32)
		d, e2 := strconv.ParseUint(b, 10, 32)
		if e1 != nil || e2 != nil || d == 0 {
			return 0, false
		}
		return float64(n) / float64(d), true
	}
	if strings.ContainsAny(s, "xX_") {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0)
}

const captureTime = "2006:01:02 15:04:05"

func validPhoto(f Field, value string) bool {
	if strings.IndexByte(value, 0) >= 0 {
		return false
	}
	switch f {
	case DateTimeOriginal, ModifiedAt:
		t, err := time.Parse(captureTime, value)
		return err == nil && t.Format(captureTime) == value
	case OffsetTimeOriginal:
		t, err := time.Parse("-07:00", value)
		return err == nil && len(value) == 6 && t.Format("-07:00") == value && value[1:3] <= "14" && (value[1:3] != "14" || value[4:] == "00")
	case GPSDirectionRef:
		return value == "T" || value == "M"
	case ExposureCompensation:
		v, ok := exposureBias(value)
		return ok && v >= math.MinInt32 && v <= math.MaxInt32
	case FocusDistance:
		v, ok := Number(value)
		return value == "infinity" || ok && v > 0 && v < math.MaxUint32
	case ISO, Flash, Orientation, ResolutionUnit, ColorSpace, WhiteBalance, ExposureProgram, MeteringMode, FocalLength35mm, FocalPlaneResolutionUnit:
		n, err := strconv.ParseUint(value, 10, 16)
		if err != nil {
			return false
		}
		switch f {
		case WhiteBalance:
			return n <= 1
		case ExposureProgram:
			return n <= 8
		case MeteringMode:
			return n <= 6 || n == 255
		case FocalPlaneResolutionUnit:
			return n >= 1 && n <= 5
		case ISO, FocalLength35mm:
			return n > 0
		case Flash:
			return n <= 127
		case Orientation:
			return n >= 1 && n <= 8
		case ResolutionUnit:
			return n >= 1 && n <= 3
		case ColorSpace:
			return n > 0
		}
		return true
	case GPSLatitude, GPSLongitude, GPSAltitude, GPSDirection, XResolution, YResolution, FocalPlaneXResolution, FocalPlaneYResolution, FocalLength, FNumber, ExposureTime:
		v, ok := Number(value)
		if !ok {
			return false
		}
		switch f {
		case GPSLatitude:
			return math.Abs(v) <= 90 && !strings.Contains(value, "/")
		case GPSLongitude:
			return math.Abs(v) <= 180 && !strings.Contains(value, "/")
		case GPSAltitude:
			return math.Abs(v) <= math.MaxUint32 && !strings.Contains(value, "/")
		case GPSDirection:
			return v >= 0 && v < 360 && !strings.Contains(value, "/")
		}
		return v > 0 && v <= math.MaxUint32
	}
	return true
}

// Keep the typed view and the RAW export on the same field mapping.
func (c *CameraMetadata) textFields() map[Field]*string {
	return map[Field]*string{
		ImageID: &c.CaptureID, CameraMake: &c.Make, CameraModel: &c.Model, CameraSerial: &c.SerialNumber,
		LensMake: &c.LensMake, LensModel: &c.LensModel, LensSerial: &c.LensSerialNumber,
		DateTimeOriginal: &c.DateTimeOriginal, OffsetTimeOriginal: &c.OffsetTimeOriginal, ModifiedAt: &c.ModifiedAt,
	}
}

func (c *CameraMetadata) settings() map[Field]**int {
	return map[Field]**int{
		Flash: &c.Flash, WhiteBalance: &c.WhiteBalance, ExposureProgram: &c.ExposureProgram, MeteringMode: &c.MeteringMode,
	}
}

func (c *CameraMetadata) measurements() map[Field]**float64 {
	return map[Field]**float64{
		ExposureTime: &c.ExposureTime, FNumber: &c.FNumber, FocalLength: &c.FocalLength,
		FocalPlaneXResolution: &c.FocalPlaneXResolution, FocalPlaneYResolution: &c.FocalPlaneYResolution,
		ExposureCompensation: &c.ExposureCompensation, FocusDistance: &c.FocusDistance,
	}
}

// WithDetails projects normalized fields into typed JSON sections. Native
// camera details from a read-only importer are retained as fallbacks.
func (m *Metadata) WithDetails() *Metadata {
	if m == nil {
		return nil
	}
	first := func(f Field) string {
		if len(m.Fields[f]) > 0 {
			return m.Fields[f][0]
		}
		return ""
	}
	number := func(f Field) *float64 {
		v, ok := Number(first(f))
		if !ok {
			return nil
		}
		return &v
	}
	integer := func(f Field) int { i, _ := strconv.Atoi(first(f)); return i }
	m.Descriptive = describe(m.Fields)
	var c CameraMetadata
	if m.Camera != nil {
		c = *m.Camera
	}
	for f, dst := range c.textFields() {
		if len(m.Fields[f]) > 0 {
			*dst = first(f)
		}
	}
	for f, dst := range c.measurements() {
		s := first(f)
		if s == "" || !validPhoto(f, s) {
			continue
		}
		switch f {
		case ExposureCompensation:
			v, _ := exposureBias(s)
			*dst = &v
		default:
			if f == FocusDistance {
				c.FocusAtInfinity = s == "infinity"
			}
			*dst = number(f)
		}
	}
	if i := integer(ISO); i > 0 {
		c.ISO = i
	}
	for f, dst := range c.settings() {
		if s := first(f); s != "" && validPhoto(f, s) {
			*dst = new(integer(f))
		}
	}
	if c.Flash != nil {
		c.FlashMode = new(*c.Flash >> 3 & 3)
		c.FlashFired = new(*c.Flash&1 != 0)
	}
	if validPhoto(FocalLength35mm, first(FocalLength35mm)) {
		c.FocalLength35mm = integer(FocalLength35mm)
	}
	if validPhoto(FocalPlaneResolutionUnit, first(FocalPlaneResolutionUnit)) {
		c.FocalPlaneResolutionUnit = integer(FocalPlaneResolutionUnit)
	}
	loc := LocationMetadata{first(Country), first(Region), first(City), first(LocationDescription)}
	if loc != (LocationMetadata{}) {
		m.Location = &loc
	}
	if c != (CameraMetadata{}) {
		m.Camera = &c
	}
	gps := GPSMetadata{number(GPSLatitude), number(GPSLongitude), number(GPSAltitude), number(GPSDirection), first(GPSDirectionRef)}
	if gps != (GPSMetadata{}) {
		m.GPS = &gps
	}
	m.technicalDetails()
	tech := m.Technical
	if v := integer(Orientation); v > 0 {
		tech.Orientation = v
	}
	if v := number(XResolution); v != nil {
		tech.XResolution = v
	}
	if v := number(YResolution); v != nil {
		tech.YResolution = v
	}
	if v := integer(ResolutionUnit); v > 0 {
		tech.ResolutionUnit = v
	}
	if v := integer(ColorSpace); v > 0 {
		tech.ColorSpace = v
	}
	if v := number(Gamma); v != nil && *v > 0 {
		tech.Gamma = v
	}
	tech.physicalDetails(m.Fields)
	if len(m.Fields[Copyright])+len(m.Fields[RightsHolder])+len(m.Fields[License])+len(m.Fields[LicenseURL])+len(m.Fields[RightsUsageTerms]) > 0 {
		m.Rights = &RightsMetadata{slices.Clone(m.Fields[Copyright]), slices.Clone(m.Fields[RightsHolder]), first(License), first(LicenseURL), first(RightsUsageTerms)}
	}
	return m
}

func validatePhotoField(format string, f Field, v string) error {
	if !PhotoField(f) || format == "ktx1" || format == "ktx2" {
		return nil
	}
	if !validPhoto(f, v) {
		return fmt.Errorf("%w: invalid %s value", ErrInvalidPatch, f)
	}
	return nil
}

// CaptureFields exposes existing read-only camera imports through Fields.
func CaptureFields(c *CameraMetadata) Fields {
	if c == nil {
		return nil
	}
	f := Fields{}
	for k, ptr := range c.textFields() {
		v := *ptr
		if v != "" {
			f[k] = []string{v}
		}
	}
	if c.ISO > 0 {
		f[ISO] = []string{strconv.Itoa(c.ISO)}
	}
	for k, ptr := range c.settings() {
		v := *ptr
		if v != nil {
			f[k] = []string{strconv.Itoa(*v)}
		}
	}
	if c.FocalLength35mm > 0 {
		f[FocalLength35mm] = []string{strconv.Itoa(c.FocalLength35mm)}
	}
	if c.FocalPlaneResolutionUnit > 0 {
		f[FocalPlaneResolutionUnit] = []string{strconv.Itoa(c.FocalPlaneResolutionUnit)}
	}
	if c.FocusAtInfinity {
		f[FocusDistance] = []string{"infinity"}
	}
	for k, ptr := range c.measurements() {
		v := *ptr
		if v != nil {
			f[k] = []string{strconv.FormatFloat(*v, 'f', -1, 64)}
		}
	}
	return f
}

// RawCameraFields returns the read-only capture fields of the camera RAW adapter.
func RawCameraFields() map[Field]FieldCapabilities {
	m := map[Field]FieldCapabilities{}
	for _, f := range rawCameraKeys {
		m[f] = FieldCapabilities{Read: true}
	}
	return m
}
