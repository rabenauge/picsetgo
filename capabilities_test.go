package picsetgo

import (
	"slices"
	"testing"
)

type describedDecoder struct {
	registryDecoder
	info FormatInfo
}

func (d describedDecoder) FormatInfo() FormatInfo { return d.info }

func TestFormatCapabilitiesUnion(t *testing.T) {
	isolatedRegistry(t)
	isolatedEncoders(t)
	Register(registryDecoder{name: "plain"})
	Register(describedDecoder{registryDecoder{name: "Both"}, FormatInfo{Extensions: []string{".input"}}})
	Register(registryDecoder{name: "both"})
	for _, key := range []string{"output", "both"} {
		if err := RegisterEncoder(&testEncoder{info: encoderInfo(key)}); err != nil {
			t.Fatal(err)
		}
	}

	list := RegisteredCodecCapabilities()
	var names []string
	for _, c := range list {
		names = append(names, c.Format)
	}
	if !slices.Equal(names, []string{"both", "output", "plain"}) {
		t.Fatalf("format keys %q", names)
	}
	both, output, plain := list[0], list[1], list[2]
	if !both.CanDecode || !both.CanEncode || both.Decoder.Extensions[0] != ".input" || both.Encoder.Extensions[0] != ".both" {
		t.Fatalf("merged codecs %+v", both)
	}
	if output.CanDecode || !output.CanEncode || output.Decoder != nil || output.Encoder == nil {
		t.Fatalf("encoder only %+v", output)
	}
	if !plain.CanDecode || plain.CanEncode || plain.Decoder.Format != "plain" || plain.Encoder != nil {
		t.Fatalf("plain decoder %+v", plain)
	}
	if _, ok := LookupCodecCapabilities("unknown"); ok {
		t.Fatal("unknown format found")
	}
}

func TestFormatCapabilitySnapshots(t *testing.T) {
	isolatedRegistry(t)
	isolatedEncoders(t)
	Register(describedDecoder{registryDecoder{name: "png"}, FormatInfo{
		Extensions: []string{".png", ".apng"}, MimeTypes: []string{"image/png"},
	}})
	if err := RegisterEncoder(&testEncoder{info: encoderInfo("png")}); err != nil {
		t.Fatal(err)
	}
	c, ok := LookupCodecCapabilities(" PNG ")
	if !ok || c.Format != "png" || c.Decoder == nil || c.Encoder == nil {
		t.Fatalf("lookup %+v", c)
	}
	c.Decoder.Extensions[0], c.Decoder.MimeTypes[0] = "changed", "changed"
	c.Encoder.Extensions[0] = "changed"
	next := RegisteredCodecCapabilities()[0]
	if next.Decoder.Extensions[0] != ".png" || next.Decoder.MimeTypes[0] != "image/png" || next.Encoder.Extensions[0] != ".png" {
		t.Fatalf("mutated snapshot %+v", next)
	}
}
