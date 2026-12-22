package packet

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestEditorialExchange(t *testing.T) {
	fields := metadata.Fields{
		"dateCreated": {"2024-02-29"}, "timeCreated": {"14:05:06-03:30"},
		"countryCode": {"DEU"}, "instructions": {"Credit the photographer"},
		"bylineTitle": {"Reporter"}, "captionWriter": {"Zoë"}, "transmissionReference": {"ABC"}, "urgency": {"4"},
		"subjectCode": {"01002003", "01003000"}, "software": {"Tool"}, "softwareVersion": {"2.0"},
	}
	var edits, remove metadata.Patch
	for f, vs := range fields {
		edits = append(edits, metadata.Change{Field: f, Op: metadata.Set, Values: vs})
		remove = append(remove, metadata.Change{Field: f, Op: metadata.Remove})
	}
	for _, xmp := range []bool{false, true} {
		write, read := RewriteIIM, ParseIIM
		if xmp {
			write, read = RewriteXMP, ParseXMP
		}
		data, err := write(nil, edits, 65535)
		if err != nil {
			t.Errorf("XMP %v: %v", xmp, err)
			continue
		}
		if xmp {
			if !bytes.Contains(data, []byte("2024-02-29T14:05:06-03:30")) || bytes.Contains(data, []byte("CreatorContactInfo")) {
				t.Fatal(string(data))
			}
		} else {
			for id, v := range map[byte]string{55: "20240229", 60: "140506-0330", 100: "DEU", 12: "IPTC:01002003", 122: "Zoë", 85: "Reporter", 65: "Tool", 70: "2.0"} {
				if !bytes.Contains(data, newDataset(2, id, v).raw) {
					t.Errorf("missing dataset 2:%d", id)
				}
			}
		}
		m, err := read(data, 65535)
		if err != nil {
			t.Fatal(err)
		}
		for f, vs := range fields {
			if !slices.Equal(m[f], vs) {
				t.Errorf("XMP %v: %s: %v", xmp, f, m[f])
			}
		}
		data, err = write(data, metadata.Patch{{Field: "timeCreated", Op: metadata.Remove}}, 65535)
		if err != nil {
			t.Fatal(err)
		}
		m, err = read(data, 65535)
		if err != nil || !slices.Equal(m["dateCreated"], fields["dateCreated"]) || len(m["timeCreated"]) != 0 {
			t.Fatal(m, err)
		}
		data, err = write(data, remove, 65535)
		if err != nil {
			t.Fatal(err)
		}
		if m, err = read(data, 65535); err != nil || len(m) != 0 {
			t.Fatal(m, err)
		}
	}
}

func TestEditorialValidation(t *testing.T) {
	for f, v := range map[metadata.Field]string{"dateCreated": "2025-02-29", "timeCreated": "14:00:00+15:01", "countryCode": "12A", "urgency": "11", "subjectCode": "IPTC:123", "rightsMarked": "yes", "metadataDate": "bad"} {
		if _, err := RewriteXMP(nil, metadata.Patch{{Field: f, Op: metadata.Set, Values: []string{v}}}, 65535); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func TestIIMAppendPreservesStructuredSubjectReference(t *testing.T) {
	orig := newDataset(2, 12, "IPTC:01002003:arts:film:").raw
	b, err := RewriteIIM(orig, metadata.Patch{{Field: metadata.SubjectCode, Op: metadata.Add, Values: []string{"01003000"}}}, 4096)
	if err != nil || !bytes.HasPrefix(b, orig) {
		t.Fatal(string(b), err)
	}
}

func TestEditorialPersonalData(t *testing.T) {
	var p metadata.Patch
	for f, v := range map[metadata.Field]string{metadata.CountryCode: "DEU", metadata.BylineTitle: "Reporter", metadata.CaptionWriter: "Ada", metadata.TransmissionReference: "Job", metadata.Instructions: "Credit", metadata.DigitizationDate: "2025-01-02", metadata.DigitizationTime: "03:04:05+00:00"} {
		p = append(p, metadata.Change{Field: f, Op: metadata.Set, Values: []string{v}})
	}
	for _, xmp := range []bool{false, true} {
		write, read, sanitize := RewriteIIM, ParseIIM, SanitizeIIM
		if xmp {
			write, read, sanitize = RewriteXMP, ParseXMP, SanitizeXMP
		}
		b, err := write(nil, p, 65535)
		if err != nil {
			t.Fatal(err)
		}
		clean, err := sanitize(b, metadata.RemoveGPS, 65535)
		if err != nil {
			t.Fatal(err)
		}
		m, err := read(clean, 65535)
		if err != nil || len(m) != len(p)-1 || len(m[metadata.CountryCode]) != 0 {
			t.Fatal(m, err)
		}
		clean, err = sanitize(b, metadata.RemovePersonalData, 65535)
		if err != nil {
			t.Fatal(err)
		}
		m, err = read(clean, 65535)
		if err != nil || len(m) != 0 {
			t.Fatal(m, err)
		}
	}
}
