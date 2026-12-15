package texturemobile

var pkmFormats = [...]Format{
	0: ETC1, 1: ETC2RGB, // Type 2 is reserved.
	3: ETC2RGBA, 4: ETC2A1, 5: EACR, 6: EACRG,
	7: EACRSigned, 8: EACRGSigned,
	9: ETC2RGB, 10: ETC2RGBA, 11: ETC2A1,
}

// PKM maps a PKM color format code to its block layout.
func PKM(id uint32) Format {
	if id >= uint32(len(pkmFormats)) {
		return 0
	}
	return pkmFormats[id]
}
