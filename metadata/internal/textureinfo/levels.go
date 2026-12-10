// Package textureinfo shares dimension calculations between texture adapters.
package textureinfo

import "github.com/rabenauge/picsetgo/metadata"

// Levels returns the declared mipmap geometry with absent axes kept at zero.
// The caller validates the mipmap count before allocating the result.
func Levels(width, height, depth, count uint32) []metadata.TextureLevel {
	levels := make([]metadata.TextureLevel, count)
	for level := range levels {
		levels[level].Width = max(1, width>>level)
		if height != 0 {
			levels[level].Height = max(1, height>>level)
		}
		if depth != 0 {
			levels[level].Depth = max(1, depth>>level)
		}
	}
	return levels
}
