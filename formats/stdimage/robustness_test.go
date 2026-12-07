package stdimage_test

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/formats/iff"
	"github.com/rabenauge/picsetgo/formats/netpbm"
)

func TestTruncatedIFFPaletteDoesNotAllocateDeclaredSize(t *testing.T) {
	data := make([]byte, 20)
	copy(data, "FORM")
	copy(data[8:], "ILBMCMAP")
	binary.BigEndian.PutUint32(data[4:], 48*1024*1024+12)
	binary.BigEndian.PutUint32(data[16:], 48*1024*1024)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := iff.DecodeConfig(bytes.NewReader(data))
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("truncated CMAP accepted")
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 256*1024 {
		t.Fatalf("truncated palette allocated %d bytes", allocated)
	}
}

func TestPAMConfigBoundsHeaderMemory(t *testing.T) {
	data := []byte("P7\n#" + strings.Repeat("a", 2*1024*1024))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := netpbm.DecodeConfig(bytes.NewReader(data))
	runtime.ReadMemStats(&after)
	if err == nil {
		t.Fatal("unterminated oversized header accepted")
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 256*1024 {
		t.Fatalf("oversized PAM header allocated %d bytes", allocated)
	}
}

func TestPAMConfigBoundsTotalHeader(t *testing.T) {
	data := "P7\n" + strings.Repeat("ignored value\n", 100000) + "WIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\nENDHDR\n"
	if _, err := netpbm.DecodeConfig(strings.NewReader(data)); err == nil {
		t.Fatal("oversized aggregate PAM header accepted")
	}
}

func TestIFFConfigRejectsUnsupportedTruecolorMask(t *testing.T) {
	data := iffFixture("ILBM", 24, "BODY", true)
	if _, err := iff.DecodeConfig(bytes.NewReader(data)); err == nil {
		t.Fatal("unsupported 24-bit transparent-color masking accepted")
	}
}
