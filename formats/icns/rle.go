package icns

import "errors"

// unpackChannels expands each plane directly into an interleaved NRGBA buffer.
func unpackChannels(pix, data []byte, channels []int) error {
	for _, channel := range channels {
		for offset := channel; offset < len(pix); {
			if len(data) == 0 {
				return errors.New("truncated ICNS color plane")
			}
			control := int(data[0])
			data = data[1:]
			count, bytesRead := control+1, control+1
			if control >= 128 {
				count, bytesRead = control-125, 1
			}
			if count > (len(pix)-offset+3)/4 || bytesRead > len(data) {
				return errors.New("ICNS color run exceeds its plane or element")
			}
			if control >= 128 {
				value := data[0]
				for range count {
					pix[offset] = value
					offset += 4
				}
			} else {
				for _, value := range data[:count] {
					pix[offset] = value
					offset += 4
				}
			}
			data = data[bytesRead:]
		}
	}
	if len(data) > 1 || len(data) == 1 && data[0] != 0 {
		return errors.New("unexpected trailing ICNS color data")
	}
	return nil
}

// packPlane encodes literal blocks of at most 128 bytes and repeats of 3–130.
func packPlane(dst, plane []byte) []byte {
	for len(plane) != 0 {
		if count := repeatCount(plane); count >= 3 {
			dst = append(dst, byte(count+125), plane[0])
			plane = plane[count:]
			continue
		}
		count := 1
		for count < min(128, len(plane)) && repeatCount(plane[count:]) < 3 {
			count++
		}
		dst = append(dst, byte(count-1))
		dst = append(dst, plane[:count]...)
		plane = plane[count:]
	}
	return dst
}

func repeatCount(plane []byte) int {
	count := 1
	for count < min(130, len(plane)) && plane[count] == plane[0] {
		count++
	}
	return count
}
