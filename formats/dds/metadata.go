package dds

type DDSMetadata struct {
	Compression       string `json:"compression"` // e.g., "DXT1", "DXT3", "DXT5"
	DxgiFormat        string `json:"dxgiFormat,omitempty"`
	ResourceDimension string `json:"resourceDimension,omitempty"`
	AlphaMode         string `json:"alphaMode,omitempty"`
	SRGB              bool   `json:"sRGB"`
	MipmapCount       int    `json:"mipmapCount"`
}

// SystemName returns the underlying platform or API environment.
func (m DDSMetadata) SystemName() string {
	return "DirectX"
}

// Fields exports all hardware/format-specific properties for CLI and JSON output.
func (m DDSMetadata) Fields() map[string]any {
	fields := map[string]any{
		"system":      m.SystemName(),
		"compression": m.Compression,
		"sRGB":        m.SRGB,
		"mipmapCount": m.MipmapCount,
	}
	if m.DxgiFormat != "" {
		fields["dxgiFormat"] = m.DxgiFormat
	}
	if m.ResourceDimension != "" {
		fields["resourceDimension"] = m.ResourceDimension
	}
	if m.AlphaMode != "" {
		fields["alphaMode"] = m.AlphaMode
	}
	return fields
}
