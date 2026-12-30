package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo"
)

// A fresh process prevents earlier images, generated photos and native
// worker processes from raising the high-water mark of the next case.
func peakRSS(data []byte) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(exe, "-peak-child", strconv.Itoa(len(data)))
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(out))
	if n, err := strconv.ParseUint(value, 10, 64); err != nil || n == 0 {
		return "", fmt.Errorf("invalid peak RSS %q", value)
	}
	return value, nil
}

func measurePeak(size int) error {
	if size < 1 || size > 64<<20 {
		return fmt.Errorf("invalid input length %d", size)
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(os.Stdin, data); err != nil {
		return err
	}
	img, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{})
	if err != nil {
		return err
	}
	status, err := os.ReadFile("/proc/self/status")
	runtime.KeepAlive(img)
	runtime.KeepAlive(data)
	if err != nil {
		return err
	}
	peak, err := highWaterKiB(string(status))
	if err != nil {
		return err
	}
	_, err = fmt.Println(peak)
	return err
}

func highWaterKiB(status string) (uint64, error) {
	for line := range strings.SplitSeq(status, "\n") {
		if rest, ok := strings.CutPrefix(line, "VmHWM:"); ok {
			fields := strings.Fields(rest)
			if len(fields) == 2 && fields[1] == "kB" {
				if n, err := strconv.ParseUint(fields[0], 10, 64); err == nil && n > 0 {
					return n, nil
				}
			}
			break
		}
	}
	return 0, fmt.Errorf("missing or invalid VmHWM in /proc/self/status")
}
