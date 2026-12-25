package testfixture

import "encoding/binary"

func SER() []byte {
	b := make([]byte, 178)
	copy(b, "LUCAM-RECORDER")
	copy(b[42:], "Ana")
	copy(b[82:], "Cam")
	le := binary.LittleEndian
	for i, v := range []uint32{0, 101, 0, 1, 1, 16, 2} {
		le.PutUint32(b[14+i*4:], v)
	}
	b = append(b, 1, 0, 2, 0, 3, 0, 4, 0, 5, 0, 6, 0)
	b = le.AppendUint64(b, 621355968000000000)
	return le.AppendUint64(b, 621355968000400000)
}

func XISFHeader(xml string) []byte {
	b := make([]byte, 16)
	copy(b, "XISF0100")
	binary.LittleEndian.PutUint32(b[8:], uint32(len(xml)))
	return append(b, xml...)
}
func XISF() []byte {
	b := XISFHeader(`<xisf version="1.0" xmlns="http://www.pixinsight.com/xisf">
 <Image geometry="1:1:1" sampleFormat="UInt16" colorSpace="Gray" location="inline:base64">NBI=</Image>
 <Image id="Sky" geometry="2:1:3" sampleFormat="UInt8" colorSpace="RGB" location="attachment:512:6"><FITSKeyword name="OBJECT" value="'M42'"/><Property id="Instrument:Camera:Name" type="String">Cam</Property></Image></xisf>`)
	return append(append(b, make([]byte, 512-len(b))...), 1, 2, 3, 4, 5, 6)
}
