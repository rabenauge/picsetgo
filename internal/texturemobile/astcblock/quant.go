// Adapted from go-astc-encoder and Arm astcenc under Apache-2.0. See NOTICE.
package astcblock

// quantMethod is an ASTC integer-sequence quantization mode.
//
// The numeric values are specified by the ASTC format and must not be reordered.
type quantMethod uint8

const (
	quant2   quantMethod = 0
	quant6   quantMethod = 4
	quant32  quantMethod = 11
	quant256 quantMethod = 20
)
