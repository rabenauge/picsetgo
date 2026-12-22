package packet

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestCaptureTags(t *testing.T) {
	fields := metadata.Fields{
		"digitizedAt": {"2025:01:02 03:04:05"}, "offsetTime": {"-04:00"}, "subSecTime": {"100"}, "subSecTimeOriginal": {"007"}, "subSecTimeDigitized": {"03"},
		"cameraOwnerName": {"Ada"}, "gpsDateStamp": {"2024:02:29"}, "gpsTimeStamp": {"03:04:05.125"}, "gpsSpeed": {"12.5"}, "gpsSpeedRef": {"K"}, "gpsMapDatum": {"WGS-84"},
		"lensSpecification": {"24/1 70/1 28/10 40/10"}, "lightSource": {"1"}, "exposureMode": {"2"}, "sceneCaptureType": {"1"}, "digitalZoomRatio": {"1.5"}, "contrast": {"0"}, "saturation": {"2"}, "sharpness": {"1"},
	}
	var patch, remove metadata.Patch
	for f, vs := range fields {
		patch = append(patch, metadata.Change{Field: f, Op: metadata.Set, Values: vs})
		remove = append(remove, metadata.Change{Field: f, Op: metadata.Remove})
	}
	for _, xmp := range []bool{false, true} {
		write, read := RewriteEXIF, ParseEXIF
		if xmp {
			write, read = RewriteXMP, ParseXMP
		}
		b, err := write(nil, patch, 65535)
		if err != nil {
			t.Errorf("XMP %v: %v", xmp, err)
			continue
		}
		got, err := read(b, 65535)
		if err != nil {
			t.Fatal(err)
		}
		for f, vs := range fields {
			if !slices.Equal(got[f], vs) {
				t.Errorf("XMP %v: %s: %v", xmp, f, got[f])
			}
		}
		if xmp && !bytes.Contains(b, []byte("2024-02-29T03:04:05.125Z")) {
			t.Errorf("missing UTC time: %s", b)
		}
		b, err = write(b, remove, 65535)
		if err != nil {
			t.Fatal(err)
		}
		got, err = read(b, 65535)
		if err != nil || len(got) != 0 {
			t.Fatal(got, err)
		}
	}
}

func TestCaptureValidation(t *testing.T) {
	for f, v := range map[metadata.Field]string{"gpsDateStamp": "2025:02:29", "gpsTimeStamp": "24:01:00", "gpsSpeed": "-1", "gpsSpeedRef": "T", "offsetTime": "+14:30", "offsetTimeDigitized": "-15:00", "subSecTimeOriginal": "1x", "subSecTime": "", "lensSpecification": "1/0 2/1 3/1 4/1", "contrast": "3", "sceneCaptureType": "4", "digitalZoomRatio": "-1"} {
		_, err := RewriteEXIF(nil, metadata.Patch{{Field: f, Op: metadata.Set, Values: []string{v}}}, 65535)
		if !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("%s: %v", f, err)
		}
	}
}

func TestDigitizedTimeEXIF(t *testing.T) {
	stamp := "2025-01-02T03:04:05.007+01:30"
	data, err := RewriteEXIF(nil, metadata.Patch{{Field: metadata.DigitizedAt, Op: metadata.Set, Values: []string{stamp}}}, 65535)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseEXIF(data, 65535)
	if err != nil || !slices.Equal(got[metadata.DigitizedAt], []string{stamp}) || !slices.Equal(got["offsetTimeDigitized"], []string{"+01:30"}) || !slices.Equal(got["subSecTimeDigitized"], []string{"007"}) {
		t.Fatal(got, err)
	}
}

func TestDigitizedComponentEdit(t *testing.T) {
	p := metadata.Patch{
		{Field: metadata.DigitizedAt, Op: metadata.Set, Values: []string{"2025-01-02T03:04:05.007+01:30"}},
		{Field: metadata.OffsetTimeDigitized, Op: metadata.Set, Values: []string{"-03:00"}},
	}
	b, err := RewriteEXIF(nil, p, 65535)
	if err != nil {
		t.Fatal(err)
	}
	f, err := ParseEXIF(b, 65535)
	if err != nil || !slices.Equal(f[metadata.DigitizedAt], []string{"2025-01-02T03:04:05.007-03:00"}) {
		t.Fatal(f, err)
	}
}

func TestXMPCapturePrecision(t *testing.T) {
	data := []byte(`<rdf:RDF xmlns:rdf="` + rdfNS + `"><rdf:Description xmlns:exif="` + exifNS + `" exif:DateTimeOriginal="2024-06-02T18:17:16.0070+02:00"/></rdf:RDF>`)
	b, err := RewriteXMP(data, metadata.Patch{{Field: metadata.OffsetTimeOriginal, Op: metadata.Set, Values: []string{"-01:00"}}}, 4096)
	if err != nil || !bytes.Contains(b, []byte("2024-06-02T18:17:16.0070-01:00")) {
		t.Fatal(string(b), err)
	}
}
