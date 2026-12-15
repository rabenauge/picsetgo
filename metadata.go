package picsetgo

// Metadata describes platform-specific data in the Hardware field of [Image].
// For the independent container reader and editor, see
// [github.com/rabenauge/picsetgo/metadata].
type Metadata interface {
	// SystemName returns the platform (e.g., "Amiga", "Atari ST", "PlayStation").
	SystemName() string

	// Fields provides a map containing hardware details for CLI and JSON export.
	Fields() map[string]any
}
