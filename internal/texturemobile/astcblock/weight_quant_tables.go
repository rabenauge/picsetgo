// Adapted from go-astc-encoder and Arm astcenc under Apache-2.0. See NOTICE.
package astcblock

// Weight quantization only uses quant methods QUANT_2 .. QUANT_32.
// These tables are copied from Source/astcenc_weight_quant_xfer_tables.cpp.

var weightUnscrambleAndUnquantMap = [12][32]uint8{
	{0, 64},                                // 2 levels
	{0, 32, 64},                            // 3 levels
	{0, 21, 43, 64},                        // 4 levels
	{0, 16, 32, 48, 64},                    // 5 levels
	{0, 64, 12, 52, 25, 39},                // 6 levels
	{0, 9, 18, 27, 37, 46, 55, 64},         // 8 levels
	{0, 64, 7, 57, 14, 50, 21, 43, 28, 36}, // 10 levels
	{0, 64, 17, 47, 5, 59, 23, 41, 11, 53, 28, 36},                                                                              // 12 levels
	{0, 4, 8, 12, 17, 21, 25, 29, 35, 39, 43, 47, 52, 56, 60, 64},                                                               // 16 levels
	{0, 64, 16, 48, 3, 61, 19, 45, 6, 58, 23, 41, 9, 55, 26, 38, 13, 51, 29, 35},                                                // 20 levels
	{0, 64, 8, 56, 16, 48, 24, 40, 2, 62, 11, 53, 19, 45, 27, 37, 5, 59, 13, 51, 22, 42, 30, 34},                                // 24 levels
	{0, 2, 4, 6, 8, 10, 12, 14, 16, 18, 20, 22, 24, 26, 28, 30, 34, 36, 38, 40, 42, 44, 46, 48, 50, 52, 54, 56, 58, 60, 62, 64}, // 32 levels
}
