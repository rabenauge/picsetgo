// Adapted from go-astc-encoder and Arm astcenc under Apache-2.0. See NOTICE.
package astcblock

import (
	"encoding/binary"
	"math/bits"
)

type symBlockType uint8

const (
	symBlockNonConst symBlockType = iota
	symBlockConstU16
	symBlockConstF16
	symBlockError
)

type symbolicBlock struct {
	blockType symBlockType

	xWeights, yWeights int
	partitionCount     uint8
	partitionIndex     uint16
	colorFormats       [blockMaxPartitions]uint8
	colorValues        [blockMaxPartitions][blockMaxColorValues]uint8
	plane2Component    int8

	weights       [blockMaxWeights]uint8 // Unquantized weights (0..64), with plane 2 at +32.
	constantColor [4]uint16
}

func physicalToSymbolic(block []byte, blockX, blockY int) (scb symbolicBlock) {
	if len(block) < 16 {
		scb.blockType = symBlockError
		return scb
	}

	blockMode := int(readBits(11, 0, block))
	if (blockMode & 0x1FF) == 0x1FC {
		// Constant color block (including void-extent blocks).
		scb.blockType = symBlockConstU16
		if (blockMode & 0x200) != 0 {
			scb.blockType = symBlockConstF16
		}

		scb.partitionCount = 0
		for i := 0; i < 4; i++ {
			scb.constantColor[i] = binary.LittleEndian.Uint16(block[8+2*i : 10+2*i])
		}

		// Validate void-extent fields (matches reference decoder behavior).
		rsv := int(readBits(2, 10, block))
		if rsv != 3 {
			scb.blockType = symBlockError
			return scb
		}

		vxLowS := int(readBits(8, 12, block)) | (int(readBits(5, 12+8, block)) << 8)
		vxHighS := int(readBits(13, 25, block))
		vxLowT := int(readBits(8, 38, block)) | (int(readBits(5, 38+8, block)) << 8)
		vxHighT := int(readBits(13, 51, block))

		allOnes := vxLowS == 0x1FFF && vxHighS == 0x1FFF && vxLowT == 0x1FFF && vxHighT == 0x1FFF
		if (vxLowS >= vxHighS || vxLowT >= vxHighT) && !allOnes {
			scb.blockType = symBlockError
		}

		return scb
	}

	// Decode block mode and validate for the given block size.
	xWeights, yWeights, isDualPlane, weightQuant, weightBits, ok := decodeBlockMode2D(blockMode)
	if !ok || xWeights > blockX || yWeights > blockY {
		scb.blockType = symBlockError
		return scb
	}
	scb.xWeights, scb.yWeights = xWeights, yWeights
	weightCount := xWeights * yWeights
	realWeightCount := weightCount
	if isDualPlane {
		realWeightCount *= 2
	}

	partitionCount := int(readBits(2, 11, block)) + 1
	scb.partitionCount = uint8(partitionCount)

	// Decode weights. The weight stream is stored reversed in the physical block.
	loBlock := binary.LittleEndian.Uint64(block[0:8])
	hiBlock := binary.LittleEndian.Uint64(block[8:16])

	bitsForWeights := weightBits
	belowWeightsPos := 128 - bitsForWeights

	var indices [blockMaxWeights]uint8
	loW := bits.Reverse64(hiBlock)
	hiW := bits.Reverse64(loBlock)
	btqW := btqCounts[weightQuant]
	decodeISE128(int(btqW.bits), btqW.trits, btqW.quints, realWeightCount, loW, hiW, 0, indices[:])

	uqMap := &weightUnscrambleAndUnquantMap[weightQuant]
	if isDualPlane {
		for i := 0; i < weightCount; i++ {
			scb.weights[i] = uqMap[indices[2*i]]
			scb.weights[i+weightsPlane2Offset] = uqMap[indices[2*i+1]]
		}
	} else {
		for i := 0; i < weightCount; i++ {
			scb.weights[i] = uqMap[indices[i]]
		}
	}

	if isDualPlane && partitionCount == 4 {
		scb.blockType = symBlockError
		return scb
	}

	colorFormats := [blockMaxPartitions]int{}
	encodedTypeHighPartSize := 0
	if partitionCount == 1 {
		colorFormats[0] = int(readBits(4, 13, block))
		scb.partitionIndex = 0
	} else {
		encodedTypeHighPartSize = (3 * partitionCount) - 4
		belowWeightsPos -= encodedTypeHighPartSize
		encodedType := int(readBits(6, 13+partitionIndexBits, block)) |
			(int(readBits(encodedTypeHighPartSize, belowWeightsPos, block)) << 6)
		baseclass := encodedType & 0x3
		if baseclass == 0 {
			for i := 0; i < partitionCount; i++ {
				colorFormats[i] = (encodedType >> 2) & 0xF
			}
			belowWeightsPos += encodedTypeHighPartSize
			encodedTypeHighPartSize = 0
		} else {
			bitpos := 2
			baseclass--
			for i := 0; i < partitionCount; i++ {
				colorFormats[i] = (((encodedType >> bitpos) & 1) + baseclass) << 2
				bitpos++
			}
			for i := 0; i < partitionCount; i++ {
				colorFormats[i] |= (encodedType >> bitpos) & 3
				bitpos += 2
			}
		}

		scb.partitionIndex = uint16(readBits(partitionIndexBits, 13, block))
	}

	for i := 0; i < partitionCount; i++ {
		scb.colorFormats[i] = uint8(colorFormats[i])
	}

	colorIntCount := 0
	for i := 0; i < partitionCount; i++ {
		endpointClass := colorFormats[i] >> 2
		colorIntCount += (endpointClass + 1) * 2
	}
	if colorIntCount > blockMaxColorInts {
		scb.blockType = symBlockError
		return scb
	}

	colorBitsArr := [...]int{-1, 115 - 4, 113 - 4 - partitionIndexBits, 113 - 4 - partitionIndexBits, 113 - 4 - partitionIndexBits}
	colorBits := colorBitsArr[partitionCount] - bitsForWeights - encodedTypeHighPartSize
	if isDualPlane {
		colorBits -= 2
	}
	if colorBits < 0 {
		colorBits = 0
	}

	colorQuantLevel := quantLevelForISELUT[colorIntCount][colorBits]
	if colorQuantLevel < int16(quant6) {
		scb.blockType = symBlockError
		return scb
	}
	quantMode := quantMethod(colorQuantLevel)

	var valuesToDecode [blockMaxColorInts]uint8
	startBit := 17
	if partitionCount != 1 {
		startBit = 19 + partitionIndexBits
	}
	btqC := btqCounts[quantMode]
	decodeISE128(int(btqC.bits), btqC.trits, btqC.quints, colorIntCount, loBlock, hiBlock, startBit, valuesToDecode[:])

	unpackTable := colorScrambledPquantToUquantTables[int(quantMode)-int(quant6)]
	valueOff := 0
	for i := 0; i < partitionCount; i++ {
		vals := 2*(colorFormats[i]>>2) + 2
		for j := 0; j < vals; j++ {
			scb.colorValues[i][j] = unpackTable[valuesToDecode[valueOff+j]]
		}
		valueOff += vals
	}

	scb.plane2Component = -1
	if isDualPlane {
		scb.plane2Component = int8(readBits(2, belowWeightsPos-2, block))
	}

	return scb
}
