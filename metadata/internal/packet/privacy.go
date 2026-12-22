package packet

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/rabenauge/picsetgo/internal/exifcomment"
	"github.com/rabenauge/picsetgo/metadata"
)

// PrivateName covers both XMP properties and named text fields. Match local
// names independently of vendor namespaces, including repeated properties.
func PrivateName(name string, p metadata.Privacy) bool {
	name = name[strings.LastIndexByte(name, ':')+1:]
	name = strings.Map(func(r rune) rune {
		if r == ' ' || r == '_' || r == '-' {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
	if strings.HasPrefix(name, "gps") || strings.HasPrefix(name, "location") {
		return p.Removes(metadata.RemoveGPS)
	}
	switch name {
	case "latitude", "longitude", "altitude", "city", "country", "countrycode", "countryname", "state",
		"province", "provincestate", "sublocation", "worldregion", "geotag", "geolocation":
		return p.Removes(metadata.RemoveGPS)
	case "serialnumber", "bodyserialnumber", "cameraserialnumber", "cameraserial", "internalserialnumber",
		"camerabodyserialnumber", "deviceserialnumber":
		return p.Removes(metadata.RemoveCameraSerial)
	case "lensserialnumber", "lensserial", "lensinternalserialnumber":
		return p.Removes(metadata.RemoveLensSerial)
	case "comment", "comments", "usercomment", "xpcomment", "note", "notes":
		return p.Removes(metadata.RemoveComments)
	case "history", "derivedfrom", "documentid", "imageuniqueid", "originaldocumentid", "instanceid", "ancestors",
		"documentancestors", "savedby", "metadatadate", "modifydate", "edits", "versions", "lastmodifiedby":
		return p.Removes(metadata.RemoveHistory)
	case "thumbnail", "thumbnails", "thumbnailimage", "preview", "previewimage", "previews":
		return p.Removes(metadata.RemoveThumbnails)
	case "rights", "copyright", "copyrightnotice", "rightsholder":
		return p.Removes(metadata.RemovePersonalData) && p&metadata.KeepCopyright == 0
	case "custom", "organization", "projectname", "headline", "category", "supplementalcategories", "website", "label", "imageid", "digitizedat", "createdat", "creator", "author", "xpauthor", "authors", "artist", "owner", "ownername", "cameraownername",
		"cameraowner", "byline", "bylinetitle", "authorsposition", "publisher", "contributor", "credit", "source",
		"contact", "creatorcontactinfo", "email", "url", "address", "phone", "personinimage",
		"personinimagewdetails", "regioninfo", "regions", "people", "creatorid", "captionwriter",
		"writer", "description", "subject", "keywords", "caption", "instructions", "usageterms", "license", "licenseurl", "offsettimeoriginal", "offsettime", "offsettimedigitized", "subsectime", "subsectimeoriginal", "subsectimedigitized", "webstatement",
		"marked", "licensor", "copyrightowner", "imagecreator", "about", "serial", "identifier", "nickname",
		"hostcomputer", "user", "username", "datetimeoriginal", "datetimedigitized", "createdate", "datecreated",
		"creationtime", "digitizationdate", "digitizationtime", "transmissionreference", "subjectcode", "date", "timecreated", "datetime", "datetimecreated", "makernote", "capdate", "utcoffset":
		return p.Removes(metadata.RemovePersonalData)
	case "legacyiptcdigest":
		return p.Removes(metadata.RemovePersonalData | metadata.RemoveGPS | metadata.RemoveThumbnails)
	}
	return p.Removes(metadata.RemovePersonalData) && (strings.HasPrefix(name, "ciadr") || strings.HasPrefix(name, "citel") || strings.HasPrefix(name, "ciemail") || strings.HasPrefix(name, "ciurl"))
}

// SanitizeXMP keeps untouched XML byte ranges, including namespace prefixes.
// Stripping with a copyright exception builds a fresh packet containing only
// the normalized rights notice, never untrusted siblings or qualifiers.
func SanitizeXMP(data []byte, p metadata.Privacy, limit int) ([]byte, error) {
	if p.Removes(metadata.StripMetadata) {
		if p&metadata.KeepCopyright == 0 {
			return nil, nil
		}
		fields, err := ParseXMP(data, limit)
		if err != nil {
			return nil, err
		}
		rights, ok := fields[metadata.Copyright]
		if !ok {
			return nil, nil
		}
		if len(rights) != 1 {
			return nil, fmt.Errorf("%w: ambiguous XMP rights", metadata.ErrUnsupported)
		}
		return RewriteXMP(nil, metadata.Patch{{Op: metadata.Set, Field: metadata.Copyright, Values: rights}}, limit)
	}
	// Validate the full tree and its resource limits before filtering.
	if _, err := openXMP(data, limit); err != nil {
		return nil, err
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	var out []byte
	pos := 0
	drop := func(start, end int) { out = append(out, data[pos:start]...); pos = end }
	for {
		start := int(d.InputOffset())
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		end := int(d.InputOffset())
		switch v := tok.(type) {
		case xml.StartElement:
			// rdf:Description is structural, dc:description is descriptive.
			if v.Name.Space != rdfNS && PrivateName(v.Name.Local, p) {
				if err := d.Skip(); err != nil {
					return nil, err
				}
				drop(start, int(d.InputOffset()))
				continue
			}
			off := start + 1
			for off < end && !xmlSpace(data[off]) {
				off++
			}
			for _, a := range v.Attr {
				next, err := attributeEnd(data, off, end)
				if err != nil {
					return nil, err
				}
				if a.Name.Space != "xmlns" && PrivateName(a.Name.Local, p) {
					drop(off, next)
				}
				off = next
			}
		case xml.Comment:
			if p.Removes(metadata.RemoveComments) {
				drop(start, end)
			}
		}
	}
	if pos == 0 {
		return data, nil
	}
	out = append(out, data[pos:]...)
	if _, err := openXMP(out, limit); err != nil {
		return nil, err
	}
	return out, nil
}

// SanitizeIIM filters every dataset, including duplicate bylines, location
// fields and the three records that describe a preview.
func SanitizeIIM(data []byte, p metadata.Privacy, limit int) ([]byte, error) {
	if p.Removes(metadata.StripMetadata) && p&metadata.KeepCopyright == 0 {
		return nil, nil
	}
	sets, err := readIIM(data, limit)
	if err != nil {
		return nil, err
	}
	var out []byte
	var notice bool
	for _, s := range sets {
		if s.record == 2 && s.id == 116 && p&metadata.KeepCopyright != 0 {
			notice = true
		} else if p.Removes(metadata.StripMetadata) {
			if !(s.record == 1 && s.id == 90 || s.record == 2 && s.id == 0) {
				continue
			}
		} else if s.record == 2 {
			var category metadata.Privacy
			switch s.id {
			case 26, 27, 90, 92, 95, 100, 101:
				category = metadata.RemoveGPS
			case 200, 201, 202:
				category = metadata.RemoveThumbnails
			case 15, 105, 40, 120, 121, 122, 4, 12, 20, 22, 25, 30, 35, 37, 38, 45, 47, 50, 55, 60, 62, 63, 70, 80, 85, 103, 110, 115, 116, 118:
				category = metadata.RemovePersonalData
			}
			if p.Removes(category) {
				continue
			}
		} else if p.Removes(metadata.RemovePersonalData) && s.record == 1 && s.id != 90 && s.id != 0 {
			continue
		}
		out = append(out, s.raw...)
	}
	if p.Removes(metadata.StripMetadata) && !notice {
		return nil, nil
	}
	return out, nil
}

// PrivateEXIFTag classifies ordinary TIFF and ExifIFD tags. The container
// handles image layout, directory pointers and GPS subdirectories.
func PrivateEXIFTag(tag uint16, p metadata.Privacy) bool {
	switch tag {
	case 33432:
		return p.Removes(metadata.RemovePersonalData) && p&metadata.KeepCopyright == 0
	case 34853, 33550, 33922, 34264, 34735, 34736, 34737:
		return p.Removes(metadata.RemoveGPS)
	case 0xa431, 0xc62f, 0xfde8:
		return p.Removes(metadata.RemoveCameraSerial)
	case 0xa435:
		return p.Removes(metadata.RemoveLensSerial)
	case exifcomment.Tag, 0x9c9c:
		return p.Removes(metadata.RemoveComments)
	case 0x927c:
		return p.Removes(metadata.RemoveGPS | metadata.RemoveCameraSerial | metadata.RemoveLensSerial | metadata.RemoveThumbnails | metadata.RemoveHistory | metadata.RemoveComments)
	case 306, 0x9213, 0xa420, 0x935c:
		return p.Removes(metadata.RemoveHistory)
	case 269, 270, 285, 315, 316, 32781, 0x9003, 0x9004, 0x9010, 0x9011, 0x9012, 0xa430, 0x9c9d, 0x9c9e, 0x9c9f, 0x9290, 0x9291, 0x9292:
		return p.Removes(metadata.RemovePersonalData)
	}
	return false
}
