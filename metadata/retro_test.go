package metadata_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestRetroJSONPreservesNativeDeclarations(t *testing.T) {
	// Index zero, black, false and a hotspot on an axis are all explicit.
	const input = `{
		"format":"iff",
		"technical":{"interlaced":false,"pixelAspectRatio":1.25,"paletteSize":2},
		"hardware":{"system":"Amiga","fields":{"planes":1}},
		"decoderFields":{"grabX":-3},
		"native":[{"frame":0,"standard":"IFF","name":"DRNG","data":"AARAAAABAQEDAAD/AAA="}],
		"retro":{
			"platform":"Amiga","hardware":"A500","chipset":"OCS",
			"videoStandard":"PAL","displayMode":"Lowres","modeID":0,
			"nativeWidth":320,"nativeHeight":200,"pageWidth":320,"pageHeight":256,
			"bitplanes":1,"overscan":false,
			"hotspot":{"x":-3,"y":0},
			"colorRegisters":[{"index":0,"value":0},{"index":1,"value":3840}],
			"palette":["#000000ff","#ff0000ff"],
			"colorCycling":[
				{"source":"DRNG","nativeIndex":0,"low":0,"high":4,"active":true,
				 "reverse":false,"ticks":1,"timeBase":60,
				 "cells":[{"cell":3,"color":"#0000ffff"},{"cell":0,"register":0}]},
				{"source":"CRNG","low":0,"high":1,"active":false,"reverse":true},
				{"source":"CCRT","low":0,"high":1,"active":true,"reverse":true,
				 "ticks":5000000001,"timeBase":1000000}
			],
			"nativeComponents":[{"name":"colorAnimation","nativeIndex":0}]
		}
	}`
	checkRetroJSON(t, input)
}

func TestRetroJSONPreservesZeroCodesAndComponentOffsets(t *testing.T) {
	const input = `{"retro":{
		"platform":"C64","chipset":"VIC-II","cellWidth":8,"cellHeight":8,
		"loadAddress":0,"borderColor":0,"backgroundColor":0,
		"nativeComponents":[
			{"name":"bitmap","offset":0,"size":8000},
			{"name":"screenRAM","offset":8000,"size":1000},
			{"name":"colorRAM","size":1000}
		]
	}}`
	checkRetroJSON(t, input)
}

func TestRetroDetailsUsePaletteOnlyWhenSizeUnknown(t *testing.T) {
	m := &metadata.Metadata{
		Width: 640, Height: 400,
		Fields:    metadata.Fields{metadata.PixelAspectRatio: {"2:1"}},
		Technical: &metadata.TechnicalMetadata{Interlaced: new(false)},
		Retro: &metadata.RetroMetadata{
			NativeWidth: 320, NativeHeight: 200,
			PageWidth: 320, PageHeight: 256,
			Palette:        []string{"#ffffffff", "#000000ff"},
			ColorRegisters: []metadata.ColorRegister{{Index: 0, Value: 1}},
		},
	}
	m.WithDetails()
	if m.Technical.PaletteSize != 2 {
		t.Errorf("palette size = %d, want 2", m.Technical.PaletteSize)
	}
	if m.Width != 640 || m.Height != 400 || m.Retro.NativeWidth != 320 || m.Retro.NativeHeight != 200 {
		t.Error("display and native dimensions must remain independent")
	}
	if p := m.Technical.PixelAspectRatio; p == nil || *p != 2 {
		t.Error("lost pixel aspect ratio")
	}
	if i := m.Technical.Interlaced; i == nil || *i {
		t.Error("lost explicit non-interlaced declaration")
	}
	m.Technical.PaletteSize = 16
	if got := m.WithDetails().Technical.PaletteSize; got != 16 {
		t.Errorf("declared palette size overwritten with %d", got)
	}
}

func TestRetroOmittedWithoutDeclarations(t *testing.T) {
	checkRetroJSON(t, `{"hardware":{"system":"Amiga"}}`)
}

func checkRetroJSON(t *testing.T, input string) {
	t.Helper()
	var m metadata.Metadata
	if err := json.Unmarshal([]byte(input), &m); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(&m)
	if err != nil {
		t.Fatal(err)
	}
	var want, got map[string]any
	if err := json.Unmarshal([]byte(input), &want); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("metadata after JSON round trip = %s, want %s", out, input)
	}
}
