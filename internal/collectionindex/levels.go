package collectionindex

import "github.com/rabenauge/picsetgo"

// Level describes a base texture or one independently decodable mip.
func Level(i, w, h int, decode func(picsetgo.DecodeLimits) (*picsetgo.Image, error)) picsetgo.CollectionEntry {
	kind := picsetgo.EntryTexture
	if i > 0 {
		kind = picsetgo.EntryMipLevel
	}
	return picsetgo.CollectionEntry{Info: picsetgo.EntryInfo{Kind: kind, Level: i, Width: w, Height: h}, Decode: decode}
}
