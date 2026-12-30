package metadata

import (
	"maps"
	"slices"
)

// FieldGroup is the selection unit for bulk edits. Each normalized field has
// one group, so clearing descriptions never implicitly clears rights.
type FieldGroup string

const (
	GroupDescriptive FieldGroup = "descriptive"
	GroupRights      FieldGroup = "rights"
	GroupCamera      FieldGroup = "camera"
	GroupLens        FieldGroup = "lens"
	GroupGPS         FieldGroup = "gps"
	GroupLocation    FieldGroup = "location"
	GroupCustom      FieldGroup = "custom"
	GroupTechnical   FieldGroup = "technical"
	GroupAnimation   FieldGroup = "animation"
	GroupTexture     FieldGroup = "texture"
)

// FieldDefinition describes a normalized field across adapters. Multiple
// indicates possible multiplicity. FieldCapabilities and FieldConstraints
// determine the actual operations, encoding and limits for a given format.
// Sensitive flags potential personal information, never a guarantee of safety.
// Protected excludes storage and playback declarations from bulk edits.
// Portable describes the existing MapToFormat copy policy.
type FieldDefinition struct {
	Group     FieldGroup `json:"group"`
	Type      string     `json:"type"`
	Multiple  bool       `json:"multiple"`
	Sensitive bool       `json:"sensitive"`
	Protected bool       `json:"protected"`
	Portable  bool       `json:"portable"`
}

type fieldFlags uint16

const (
	shared fieldFlags = 1 << iota
	extended
	photo
	raw
	captureSetting
	multi
	sensitive
	portable
)

type fieldSpec struct {
	FieldDefinition
	flags fieldFlags
}

func (s fieldSpec) has(flags fieldFlags) bool { return s.flags&flags != 0 }

// Keep editing groups distinct from the overlapping descriptive and
// technical views used by conversion policies.
var catalog = func() map[Field]fieldSpec {
	out := make(map[Field]fieldSpec)
	add := func(group FieldGroup, flags fieldFlags, fields ...Field) {
		if flags&raw != 0 {
			flags |= photo
		}
		if flags&photo != 0 {
			flags |= extended
		}
		for _, f := range fields {
			if _, exists := out[f]; exists {
				panic("duplicate metadata field " + string(f))
			}
			canCopy := flags&portable != 0 || flags&(shared|extended) != 0 && f != Orientation && f != ColorSpace && f != DCFormat
			out[f] = fieldSpec{FieldDefinition: FieldDefinition{
				Group: group, Type: constraint("", f).Type, Multiple: flags&multi != 0,
				Protected: group == GroupTechnical || group == GroupTexture || group == GroupAnimation,
				Sensitive: flags&sensitive != 0, Portable: canCopy}, flags: flags}
		}
	}
	add(GroupDescriptive, shared|multi|sensitive, Authors, Comments, Description, Keywords, Title)
	add(GroupDescriptive, shared|multi, Software)
	add(GroupDescriptive, extended|multi|sensitive, Contributor, Publisher)
	add(GroupDescriptive, extended|multi, Category, Language)
	add(GroupDescriptive, extended, CategoryCode, Rating, Label, SoftwareVersion)
	add(GroupDescriptive, extended|sensitive, Subtitle, Creator, Website, Contact, Subject, Organization, ProjectName, DocumentID, Source, Credit, CreatedAt, DigitizedAt)
	add(GroupDescriptive, raw|sensitive, ModifiedAt, ImageID)
	add(GroupDescriptive, sensitive, "owner")
	add(GroupRights, shared|multi|sensitive, Copyright)
	add(GroupRights, photo|multi|sensitive, RightsHolder)
	add(GroupRights, photo, License, LicenseURL, RightsUsageTerms)
	add(GroupRights, extended, CopyrightYear)
	add(GroupCustom, extended|multi|sensitive, Custom)
	add(GroupCamera, raw, CameraMake, CameraModel)
	add(GroupCamera, raw|sensitive, CameraSerial, DateTimeOriginal, OffsetTimeOriginal)
	add(GroupCamera, raw|captureSetting, Flash, ISO, FNumber, FocalLength, ExposureTime, WhiteBalance, ExposureProgram, MeteringMode,
		FocalLength35mm, ExposureCompensation, FocusDistance, FocalPlaneXResolution, FocalPlaneYResolution, FocalPlaneResolutionUnit)
	add(GroupLens, raw, LensMake, LensModel)
	add(GroupLens, raw|sensitive, LensSerial)
	add(GroupGPS, raw|sensitive, GPSLatitude, GPSLongitude, GPSAltitude)
	add(GroupGPS, photo|sensitive, GPSDirection, GPSDirectionRef, GPSDateStamp, GPSTimeStamp, GPSSpeed, GPSSpeedRef, GPSMapDatum)
	add(GroupCamera, photo|sensitive, CameraOwnerName, OffsetTime, OffsetTimeDigitized, SubSecTime, SubSecTimeOriginal, SubSecTimeDigitized)
	add(GroupLens, photo, LensSpecification)
	add(GroupCamera, photo|captureSetting, LightSource, ExposureMode, SceneCaptureType, DigitalZoomRatio, Contrast, Saturation, Sharpness)
	add(GroupLocation, raw|sensitive, Country, Region, City, LocationDescription)
	add(GroupLocation, extended|sensitive, CountryCode)
	add(GroupDescriptive, extended|sensitive, Instructions, DateCreated, TimeCreated, DigitizationDate, DigitizationTime, TransmissionReference, MetadataDate, InstanceID, Identifier)
	add(GroupDescriptive, extended|multi|sensitive, BylineTitle, CaptionWriter)
	add(GroupDescriptive, extended|multi, SubjectCode)
	add(GroupDescriptive, extended, Urgency, IntellectualGenre)
	add(GroupRights, extended, RightsMarked)
	add(GroupTechnical, extended, DCFormat)
	add(GroupTechnical, raw, Orientation, ColorSpace, XResolution, YResolution, ResolutionUnit)
	add(GroupTechnical, portable, DPI, PixelsPerMeter)
	add(GroupTechnical, 0, Gamma, PixelAspectRatio)
	add(GroupTechnical, 0, "iconType", "positionX", "positionY", "stackSize")
	add(GroupTechnical, sensitive, "defaultTool", "toolWindow")
	add(GroupTechnical, sensitive|multi, "toolTypes")
	add(GroupTexture, 0, "alphaMode", "sRGB", "swizzle")
	add(GroupAnimation, 0, FrameDuration, LoopCount)
	return out
}()

// LookupField returns a value copy. Vendor-specific adapter keys can exist
// without an entry in the shared catalog.
func LookupField(f Field) (FieldDefinition, bool) { s, ok := catalog[f]; return s.FieldDefinition, ok }

// FieldDefinitions returns an independent snapshot of the normalized catalog.
func FieldDefinitions() map[Field]FieldDefinition {
	out := make(map[Field]FieldDefinition, len(catalog))
	for f, s := range catalog {
		out[f] = s.FieldDefinition
	}
	return out
}

func fieldsWith(flag fieldFlags) []Field {
	fields := slices.Sorted(maps.Keys(catalog))
	return slices.DeleteFunc(fields, func(f Field) bool { return !catalog[f].has(flag) })
}

var sharedText = fieldsWith(shared)

// ExtendedField reports whether a field belongs to the extended XMP mapping.
func ExtendedField(f Field) bool { return catalog[f].has(extended) }

// PhotoField identifies the extended capture, GPS, location, image and rights fields.
func PhotoField(f Field) bool { return catalog[f].has(photo) }

func descriptive(f Field) bool {
	switch catalog[f].Group {
	case GroupDescriptive:
		return f != "owner"
	case GroupRights, GroupCustom:
		return true
	}
	return false
}

func technical(f Field) bool {
	s := catalog[f]
	return s.Group == GroupTechnical || s.Group == GroupTexture || s.has(captureSetting)
}

func (s fieldSpec) validate(format string, f Field, v string) error {
	if s.has(photo) {
		return validatePhotoField(format, f, v)
	}
	if s.has(extended) {
		return validateDescription(f, v)
	}
	return nil
}
