package all_test

import (
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestNativeExportDiscoveryExcludesDecoderOnlyExtensions(t *testing.T) {
	seen := make(map[string]bool)
	for _, info := range picsetgo.RegisteredExportFormatInfos() {
		seen[info.Format] = true
		for _, ext := range info.Extensions {
			if ext == ".prg" || ext == ".hires" {
				t.Errorf("export %s advertises decoder-only extension %s", info.Format, ext)
			}
		}
	}
	for _, format := range []string{"koala", "artstudio", "ilbm"} {
		if !seen[format] {
			t.Errorf("native export %s missing from discovery", format)
		}
	}
}
