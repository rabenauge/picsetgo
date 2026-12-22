package picsetgo

import (
	"encoding/json"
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

type featureDecoder struct {
	registryDecoder
	features DecoderFeatures
}

func (d featureDecoder) DecoderFeatures() DecoderFeatures { return d.features }

func TestDecoderFeatureDeclarations(t *testing.T) {
	isolatedRegistry(t)
	isolatedEncoders(t)
	Register(registryDecoder{name: "unknown"})
	Register(featureDecoder{registryDecoder{name: "partial"}, DecoderFeatures{
		SupportsAnimation: new(false), SupportsHDR: new(true), MaxBitDepth: 32,
	}})
	c, _ := LookupCodecCapabilities("partial")
	f := c.DecoderCapabilities
	if f == nil || f.SupportsAnimation == nil || *f.SupportsAnimation || f.SupportsHDR == nil || !*f.SupportsHDR || f.SupportsTransparency != nil || f.MaxBitDepth != 32 {
		t.Fatalf("partial decoder declaration %+v", f)
	}
	*f.SupportsHDR = false
	again, _ := LookupCodecCapabilities("partial")
	if !*again.DecoderCapabilities.SupportsHDR {
		t.Fatal("snapshot changed the decoder declaration")
	}
	c, _ = LookupCodecCapabilities("unknown")
	if c.DecoderCapabilities.SupportsAnimation != nil || c.DecoderCapabilities.MaxBitDepth != 0 {
		t.Fatalf("invented features for a plain decoder: %+v", c)
	}
	b, err := json.Marshal(again.DecoderCapabilities)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	if _, present := fields["supportsTransparency"]; present || fields["supportsAnimation"] != false || fields["supportsHDR"] != true {
		t.Fatalf("unknown and false should differ in JSON: %s", b)
	}
}
