package tga

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestExtensionTextRead(t *testing.T) {
	ext := make([]byte, 495)
	copy(ext[2:], " Artist ")
	copy(ext[43:], "first")
	copy(ext[205:], "third")
	copy(ext[426:], "Tool")
	copy(ext[467:], []byte{117, 0, 'b'})
	want := metadata.Fields{metadata.Authors: {" Artist "}, metadata.Comments: {"first", "", "third"}, metadata.Software: {"Tool"}}
	got, warnings := readFields(ext)
	if !reflect.DeepEqual(got, want) || len(warnings) != 0 {
		t.Fatalf("read got %v, %v", got, warnings)
	}
	copy(ext[2:42], strings.Repeat(" ", 40))
	ext[123] = '!' // Each 81-byte line requires a final NUL even after a shorter string.
	ext[426] = 0xff
	got, warnings = readFields(ext)
	if len(got) != 0 || len(warnings) != 2 {
		t.Fatalf("blank author and malformed comment/software got %v, %v", got, warnings)
	}
	original := bytes.Clone(ext)
	for _, field := range []metadata.Field{metadata.Comments, metadata.Software} {
		if _, err := editFields(ext, metadata.Patch{{Op: metadata.Remove, Field: field}}); !errors.Is(err, metadata.ErrUnsupported) {
			t.Errorf("editing malformed %s returned %v", field, err)
		}
	}
	modified, err := editFields(ext, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"New"}}})
	if err != nil || len(modified) != 495 || !bytes.Equal(modified[43:], original[43:]) || !bytes.Equal(ext, original) {
		t.Fatalf("editing independent author lost native bytes, err %v", err)
	}
}

func TestExtensionTextEdit(t *testing.T) {
	ext := make([]byte, 495)
	copy(ext[43:], "first\x00  ")
	copy(ext[426:], "Old\x00  ")
	copy(ext[467:], []byte{117, 0, 'b'})
	ext[480] = 9
	patch := metadata.Patch{
		{Op: metadata.Add, Field: metadata.Comments, Values: []string{"", "third"}},
		{Op: metadata.Set, Field: metadata.Software, Values: []string{"New"}},
	}
	want := bytes.Clone(ext)
	copy(want[205:], "third")
	clear(want[426:467])
	copy(want[426:], "New")
	got, err := editFields(ext, patch)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("edit changed unexpected bytes, err %v", err)
	}
	got, err = editFields(ext, metadata.Patch{
		{Op: metadata.Remove, Field: metadata.Software},
		{Op: metadata.Set, Field: metadata.Software, Values: []string{"Old"}},
	})
	if err != nil || got != nil {
		t.Fatalf("net no-op changed bytes, err %v", err)
	}
}

func TestExtensionTextCreate(t *testing.T) {
	got, err := editFields(nil, metadata.Patch{{Op: metadata.Remove, Field: metadata.Authors}})
	if err != nil || got != nil {
		t.Fatalf("absent author removal returned %d bytes, err %v", len(got), err)
	}
	name, line := strings.Repeat("A", 40), strings.Repeat("B", 80)
	got, err = editFields(nil, metadata.Patch{
		{Op: metadata.Set, Field: metadata.Authors, Values: []string{name}},
		{Op: metadata.Add, Field: metadata.Comments, Values: []string{"", "", "", line}},
	})
	want := make([]byte, 495)
	copy(want, []byte{0xef, 1})
	want[469] = ' '
	copy(want[2:], name)
	copy(want[286:], line)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("new extension differs, size %d, err %v", len(got), err)
	}
}

func TestExtensionTextConstraints(t *testing.T) {
	for _, tc := range []struct {
		field  metadata.Field
		values []string
	}{
		{metadata.Authors, []string{""}},
		{metadata.Software, []string{"  "}},
		{metadata.Authors, []string{strings.Repeat("A", 41)}},
		{metadata.Authors, []string{"a", "b"}},
		{metadata.Software, []string{"café"}},
		{metadata.Comments, []string{"first\nsecond"}},
		{metadata.Comments, []string{"a\x00b"}},
		{metadata.Comments, []string{"a", ""}},
		{metadata.Comments, []string{strings.Repeat("B", 81)}},
		{metadata.Comments, []string{"1", "2", "3", "4", "5"}},
	} {
		if err := validateTextPatch(metadata.Patch{{Op: metadata.Set, Field: tc.field, Values: tc.values}}); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Errorf("set %s %q returned %v", tc.field, tc.values, err)
		}
	}
	if err := validateTextPatch(metadata.Patch{{Op: metadata.Add, Field: metadata.Software, Values: []string{"Tool"}}}); !errors.Is(err, metadata.ErrUnsupported) {
		t.Errorf("add software returned %v", err)
	}
	add := metadata.Change{Op: metadata.Add, Field: metadata.Comments, Values: []string{"1", "2", "3"}}
	if err := validateTextPatch(metadata.Patch{add, add}); !errors.Is(err, metadata.ErrInvalidPatch) {
		t.Errorf("adding six lines returned %v", err)
	}
	ext := make([]byte, 495)
	copy(ext[124:], "line two")
	if got, err := editFields(ext, metadata.Patch{add}); !errors.Is(err, metadata.ErrInvalidPatch) || got != nil {
		t.Errorf("overflowing existing comments returned %d bytes, err %v", len(got), err)
	}
}
