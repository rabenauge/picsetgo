package testfixture

import (
	"bytes"
	"fmt"
)

// FITSHDU constructs one padded header and data unit.
func FITSHDU(data []byte, cards ...string) []byte {
	var b bytes.Buffer
	for _, card := range append(cards, "END") {
		fmt.Fprintf(&b, "%-80s", card)
	}
	for b.Len()%2880 != 0 {
		b.WriteByte(' ')
	}
	b.Write(data)
	for b.Len()%2880 != 0 {
		b.WriteByte(0)
	}
	return b.Bytes()
}

// FITS contains an empty primary header, a table and two image extensions.
func FITS() []byte {
	b := FITSHDU(nil, "SIMPLE  =                    T", "BITPIX  =                    8", "NAXIS   =                    0", "EXTEND  =                    T", "TELESCOP= 'Example 1'", "OBSERVER= 'Ada'")
	b = append(b, FITSHDU([]byte{1, 2}, "XTENSION= 'BINTABLE'", "BITPIX  = 8", "NAXIS   = 2", "NAXIS1  = 2", "NAXIS2  = 1", "PCOUNT  = 0", "GCOUNT  = 1", "TFIELDS = 1", "TFORM1  = '2B'")...)
	b = append(b, FITSHDU([]byte{0x80, 0, 0xff, 0xff, 0, 0, 0x7f, 0xff}, "XTENSION= 'IMAGE   '", "BITPIX  = 16", "NAXIS   = 2", "NAXIS1  = 2", "NAXIS2  = 2", "PCOUNT  = 0", "GCOUNT  = 1", "BZERO   = 32768", "EXTNAME = 'SCI'", "OBJECT  = 'M 31 / O''Brien' / target", "COMMENT one", "COMMENT two", "HISTORY reduced", "EXPTIME = 1.5D+01")...)
	return append(b, FITSHDU([]byte{1, 2, 3, 4, 5, 6}, "XTENSION= 'IMAGE   '", "BITPIX  = 8", "NAXIS   = 3", "NAXIS1  = 1", "NAXIS2  = 2", "NAXIS3  = 3", "PCOUNT  = 0", "GCOUNT  = 1", "EXTNAME = 'RGB'")...)
}
