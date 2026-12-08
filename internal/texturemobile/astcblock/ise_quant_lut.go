// Adapted from go-astc-encoder and Arm astcenc under Apache-2.0. See NOTICE.
package astcblock

// quantLevelForISELUT selects the most precise quantization that fits an
// endpoint stream of the given symbol count and bit length.
var quantLevelForISELUT [blockMaxColorInts + 1][129]int16

func init() {
	for cc := 1; cc <= blockMaxColorInts; cc++ {
		for b := range quantLevelForISELUT[cc] {
			best := int16(-1)
			for q := int(quant256); q >= int(quant2); q-- {
				if iseSequenceBitCount(cc, quantMethod(q)) <= b {
					best = int16(q)
					break
				}
			}
			quantLevelForISELUT[cc][b] = best
		}
	}
}
