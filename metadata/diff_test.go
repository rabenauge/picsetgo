package metadata

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestDiff(t *testing.T) {
	a := &Metadata{
		Fields:      Fields{Title: {""}, Authors: {"Ada", "Max"}, Copyright: {"© 2026"}},
		FrameFields: []Fields{{Title: {"first"}}},
		Color:       &ColorMetadata{ICCProfile: []byte("profile1")},
		Native:      []NativeBlock{{Data: []byte("secret")}},
		Animation:   &AnimationMetadata{LoopCount: new(uint32(0)), FrameCount: 1, FrameDurations: []float64{25}},
	}
	b := &Metadata{
		Fields:      Fields{Authors: {"Max", "Ada"}, Copyright: {"© 2026"}, Comments: {"new"}},
		FrameFields: []Fields{{Title: {"next"}}},
		Color:       &ColorMetadata{ICCProfile: []byte("profile2")},
		Animation:   &AnimationMetadata{LoopMode: "infinite", FrameCount: 1, FrameDurations: []float64{20}},
	}
	rows := Diff(a, b)
	var got []string
	for _, d := range rows {
		got = append(got, d.Path+" "+d.Status)
	}
	want := []string{"animation.frameCount preserved", "animation.plays preserved", "authors changed", "color.iccProfile changed", "comments added", "copyright preserved", "frame[0].durationMs changed", "frame[0].title changed", "title lost"}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
	last := rows[len(rows)-1]
	if last.After != nil || len(last.Before) != 1 || last.Before[0] != "" {
		t.Fatal(last)
	}
	rows[2].Before[0] = "changed"
	if a.Fields[Authors][0] != "Ada" {
		t.Fatal("diff aliases source")
	}
	data, err := json.Marshal(rows)
	if err != nil || strings.Contains(string(data), "c2VjcmV0") || strings.Contains(string(data), "profile1") {
		t.Fatal(string(data), err)
	}
	if empty, err := json.Marshal(Diff(nil, nil)); err != nil || string(empty) != "[]" {
		t.Fatal(string(empty), err)
	}
}
