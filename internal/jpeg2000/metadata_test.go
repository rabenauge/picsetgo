package jpeg2000

import (
	"bytes"
	codec "github.com/mrjoshuak/go-jpeg2000"
	"io"
	"os"
	"reflect"
	"testing"
)

func TestBoundedMetadata(t *testing.T) {
	for _, name := range []string{"gray16.j2k", "rgba.jp2"} {
		data, err := os.ReadFile("../../testimgs/jpeg2000/" + name)
		if err != nil {
			t.Fatal(err)
		}
		want, err := codec.DecodeMetadata(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Metadata(data)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s metadata = %+v, %v, want %+v", name, got, err, want)
		}
		header, err := io.ReadAll(metadataReader(data))
		if err != nil || len(header) >= len(data) || !bytes.HasSuffix(header, []byte{255, 0x90}) {
			t.Fatalf("%s did not stop at SOT", name)
		}
	}
}

func TestMainHeaderMarkers(t *testing.T) {
	header := J2KSignature + "\x00\x02\xff\x64\x00\x06\x00\x01\xff\x90\xff\x90"
	if got := mainHeader([]byte(header + "tile")); string(got) != header {
		t.Fatalf("truncated at embedded marker %x", got)
	}
	for _, p := range []string{"", J2KSignature + "\x00\x01\xff\x90tile", J2KSignature + "\xff\xff\xff\x90tile"} {
		if string(mainHeader([]byte(p))) != p {
			t.Fatal("shortened malformed stream")
		}
	}
}
