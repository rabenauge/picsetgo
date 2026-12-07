package tim

type TIMMetadata struct {
	VramX uint16 `json:"vramX"`
	VramY uint16 `json:"vramY"`
	Bpp   int    `json:"bpp"` // z.B. 4, 8, 16, 24 Bit
}

func (m TIMMetadata) SystemName() string {
	return "PlayStation"
}

func (m TIMMetadata) Fields() map[string]any {
	return map[string]any{
		"system": m.SystemName(),
		"vramX":  m.VramX,
		"vramY":  m.VramY,
		"bpp":    m.Bpp,
	}
}
