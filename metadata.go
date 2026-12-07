package picsetgo

type Metadata interface {
	// SystemName returns the platform (e.g., "Amiga", "Atari ST", "PlayStation").
	SystemName() string

	// Fields provides a map containing hardware details for CLI and JSON export.
	Fields() map[string]any
}
