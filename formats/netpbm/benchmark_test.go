package netpbm

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"testing"
)

func BenchmarkDecodePNM(b *testing.B) {
	const width, height = 641, 480
	for _, kind := range []byte{'2', '3', '5', '6'} {
		for _, maxval := range []int{255, 65535} {
			b.Run(fmt.Sprintf("P%c-max%d", kind, maxval), func(b *testing.B) {
				data := fmt.Appendf(nil, "P%c\n%d %d\n%d\n", kind, width, height, maxval)
				samples := width * height
				if kind == '3' || kind == '6' {
					samples *= 3
				}
				for i := range samples {
					value := (i*41 + i/7) % (maxval + 1)
					switch {
					case kind == '2' || kind == '3':
						data = strconv.AppendInt(data, int64(value), 10)
						data = append(data, ' ')
					case maxval == 255:
						data = append(data, byte(value))
					default:
						data = binary.BigEndian.AppendUint16(data, uint16(value))
					}
				}
				b.ReportAllocs()
				for b.Loop() {
					if _, err := (Decoder{}).Decode(data); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
