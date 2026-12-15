package metadata_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestSourceSelectionAndJSON(t *testing.T) {
	m := &metadata.Metadata{Fields: metadata.Fields{
		metadata.Authors: {"A", "B"}, metadata.Title: {""}, metadata.Description: {"same"},
	}}
	m.FieldSources.Record("XMP", "primary", m.Fields)
	extra := metadata.Fields{metadata.Authors: {"B", "A"}, metadata.Title: {"text"}, metadata.Description: {"same"}}
	m.FieldSources.Record("IPTC", "secondary", extra)
	extra[metadata.Title][0] = "mutated"
	m.WithDetails()
	if !slices.Equal(m.Conflicts, []metadata.Field{metadata.Authors, metadata.Title}) || m.SourcesFor("absent") != nil {
		t.Fatal(m.Conflicts)
	}
	for _, f := range []metadata.Field{metadata.Authors, metadata.Title, metadata.Description} {
		s := m.SourcesFor(f)
		if len(s) != 2 || !s[0].Selected || s[1].Selected || !slices.Equal(s[0].Values, m.Fields[f]) {
			t.Fatal(f, s)
		}
	}
	if m.SourcesFor(metadata.Title)[1].Values[0] != "text" {
		t.Fatal("recorded values changed")
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var copy metadata.Metadata
	if err = json.Unmarshal(b, &copy); err != nil {
		t.Fatal(err)
	}
	copy.WithDetails()
	if !reflect.DeepEqual(m.FieldSources, copy.FieldSources) || !slices.Equal(m.Conflicts, copy.Conflicts) {
		t.Fatal(string(b))
	}
}
