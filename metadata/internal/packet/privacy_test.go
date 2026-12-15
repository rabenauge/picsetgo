package packet

import (
	"bytes"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestPrivacyXMPSelectors(t *testing.T) {
	fields := map[metadata.Privacy]string{
		metadata.RemoveGPS: "GPSLatitude", metadata.RemoveCameraSerial: "BodySerialNumber",
		metadata.RemoveLensSerial: "LensSerialNumber", metadata.RemoveThumbnails: "Thumbnails",
		metadata.RemoveHistory: "History", metadata.RemoveComments: "UserComment",
	}
	var attrs, children string
	for _, name := range fields {
		attrs += " a:" + name + "='secret-" + name + "'"
		children += "<b:" + name + "><r:Bag><r:li>secret-" + name + "</r:li></r:Bag></b:" + name + ">"
	}
	data := []byte(`<r:RDF xmlns:r="` + rdfNS + `" xmlns:a="urn:a" xmlns:b="urn:b"><r:Description` + attrs + ` a:other="keep">` + children + `<!--note--></r:Description></r:RDF>`)
	for action := range fields {
		out, err := SanitizeXMP(data, action, 1<<16)
		if err != nil {
			t.Fatal(err)
		}
		for other, name := range fields {
			want := 2
			if action == other {
				want = 0
			}
			if bytes.Count(out, []byte("secret-"+name)) != want {
				t.Errorf("%v: %s", action, name)
			}
		}
		if !bytes.Contains(out, []byte("keep")) || bytes.Contains(out, []byte("<!--note-->")) == (action == metadata.RemoveComments) {
			t.Fatal(string(out))
		}
	}
}

func TestPrivacyNamedTextAliases(t *testing.T) {
	for name, action := range map[string]metadata.Privacy{"Camera Serial Number": metadata.RemoveCameraSerial, "Lens Serial Number": metadata.RemoveLensSerial, "exif:GPSLatitude": metadata.RemoveGPS, "XMP-xmpMM:History": metadata.RemoveHistory, "User Comment": metadata.RemoveComments, "XPAuthor": metadata.RemovePersonalData} {
		if !PrivateName(name, action) {
			t.Error(name)
		}
	}
}

func TestPrivacyKeepsPhotoshopRendering(t *testing.T) {
	// Global angle, effects visibility, HDR toning and timeline.
	for _, id := range []byte{13, 18, 46, 51} {
		raw := []byte{'8', 'B', 'I', 'M', 4, id, 0, 0, 0, 0, 0, 2, 1, 2}
		for _, p := range []metadata.Privacy{metadata.StripMetadata, metadata.RemovePersonalData} {
			out, err := SanitizeResources(t.Context(), raw, p, nil)
			if err != nil || !bytes.Equal(out, raw) {
				t.Errorf("resource %d policy %d: %v", 1024+int(id), p, err)
			}
		}
	}
}
