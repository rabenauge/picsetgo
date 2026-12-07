package atarist

import (
	"context"
	"reflect"
	"testing"
)

func TestAtariSTActualAutomaticRegistry(t *testing.T) {
	var fixture struct{ Cases []referenceCase }
	loadReference(t, "auto-cases.json", &fixture)
	if len(fixture.Cases) != 37 {
		t.Fatal("actual automatic scope", len(fixture.Cases))
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			d, e := DecodeContext(context.Background(), c.Input.Data, c.Input.Options)
			if !c.Expected.Accepted {
				if e == nil || d != nil {
					t.Fatal("automatic Original rejection ignored")
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			if d.FormatID != c.Expected.FormatID || d.ModeID != c.Expected.ModeID || digest(d.Indices) != c.Expected.IndicesSHA256 || digest(d.Pixels.Pix) != c.Expected.RGBASHA256 || !reflect.DeepEqual(d.Profile, c.Expected.Profile) || !reflect.DeepEqual(d.Components, c.Expected.Components) {
				t.Fatal("actual automatic selection/pixels/native components differ")
			}
			sameJSON(t, d.Warnings, c.Expected.Warnings, "automatic warnings")
		})
	}
}
