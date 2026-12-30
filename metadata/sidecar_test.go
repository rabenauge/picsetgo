package metadata

import (
	"bytes"
	"errors"
	"reflect"
	"testing"
)

func TestJSONSidecar(t *testing.T) {
	m := &Metadata{Fields: Fields{Authors: {"Ada", "Bodo"}, Title: {""}}, FrameFields: []Fields{nil, {Title: {"Küste"}}}, Native: []NativeBlock{{Name: "private"}}}
	data, err := ExportJSON(m)
	if err != nil || bytes.Contains(data, []byte("private")) {
		t.Fatal(string(data), err)
	}
	got, err := ImportJSON(data)
	want := Patch{{Op: Set, Field: Authors, Values: []string{"Ada", "Bodo"}}, {Op: Set, Field: Title, Values: []string{""}}, {Op: Set, Field: Title, Values: []string{"Küste"}, Frame: new(1)}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	for _, bad := range []string{`null`, `{"version":2,"fields":{}}`, `{"fields":{"title":[null]}}`, `{"fields":{"typo":["x"]}}`, `{"fields":{"title":[]}}`, `{"fields":{}}{}`, `{"version":1,"fields":{},"bad":true}`} {
		if p, err := ImportJSON([]byte(bad)); !errors.Is(err, ErrInvalidPatch) || p != nil {
			t.Errorf("%s: %v %v", bad, p, err)
		}
	}
}
