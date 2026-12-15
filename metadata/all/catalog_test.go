package all_test

import (
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func TestFieldCatalog(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	defs := metadata.FieldDefinitions()
	for _, key := range r.Formats() {
		c, err := r.Capabilities(key)
		if err != nil {
			t.Fatal(err)
		}
		for f, fc := range c.Fields {
			d, ok := metadata.LookupField(f)
			if !ok || d.Type == "" || d.Group == "" || d != defs[f] || d != c.FieldDefinitions[f] || fc.Multiple && !d.Multiple {
				t.Errorf("%s %s: %+v", key, f, d)
			}
		}
	}
	if !defs[metadata.GPSLatitude].Sensitive || defs[metadata.GPSLatitude].Group != metadata.GroupGPS || !defs[metadata.Keywords].Multiple || !defs[metadata.Orientation].Protected || defs[metadata.Orientation].Portable || defs[metadata.Copyright].Group != metadata.GroupRights || defs[metadata.Custom].Group != metadata.GroupCustom {
		t.Fatal("incorrect field classification")
	}
	delete(defs, metadata.Title)
	c, _ := r.Capabilities("jpeg")
	delete(c.FieldDefinitions, metadata.Title)
	fresh, _ := r.Capabilities("jpeg")
	if !fresh.FieldDefinitions[metadata.Title].Portable {
		t.Fatal("mutable field catalog")
	}
	if _, ok := metadata.LookupField("vendor.private"); ok {
		t.Fatal("unregistered key")
	}
}
