// Package dds reads and edits DirectDraw Surface headers under the registry
// key "dds".
//
// [Adapter] reads legacy and DX10 headers without consuming texture data.
// The Texture group describes dimensions, mipmaps, GPU compression and
// alpha interpretation. A successful read does not validate texel data.
//
// [AlphaMode] changes the DX10 alpha declaration or switches between matching
// legacy DXT2/DXT3 and DXT4/DXT5 codes. Only DX10 supports removing the
// alpha declaration. [SRGB] requires a matching pair of linear and sRGB
// DXGI formats. Edits preserve the texture bytes, so changing a declaration
// can affect rendering. DDS has no privacy cleanup operation.
package dds
