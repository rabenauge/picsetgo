package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Keep native decoders isolated. The benchmark measures their library calls
// inside the worker, excluding process startup, pipe traffic and validation.
type worker struct {
	name, path string
	runs       int
	cmd        *exec.Cmd
	in         io.WriteCloser
	out        *bufio.Scanner
}

func (w *worker) start() error {
	cmd := exec.Command(w.path, w.name, strconv.Itoa(w.runs))
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "OMP_NUM_THREADS=1", "MAGICK_THREAD_LIMIT=1", "VIPS_CONCURRENCY=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	w.cmd, w.in, w.out = cmd, in, bufio.NewScanner(out)
	if !w.out.Scan() {
		w.close()
		return fmt.Errorf("failed to initialize %s", w.name)
	}
	fmt.Fprintln(os.Stderr, w.name, w.out.Text())
	return nil
}

func (w *worker) close() {
	if w.cmd != nil {
		w.in.Close()
		w.cmd.Wait()
		w.cmd = nil
	}
}

type result struct {
	status, loader string
	ns             int64
	mae            string
}

func (w *worker) measure(data []byte, ref reference) (result, error) {
	if ref.frames > 1 {
		return result{status: "multi"}, nil
	}
	if w.cmd == nil {
		if err := w.start(); err != nil {
			return result{}, err
		}
	}
	cmd := w.cmd
	timeout := time.AfterFunc(30*time.Second, func() { cmd.Process.Kill() })
	defer timeout.Stop()
	_, err := fmt.Fprintln(w.in, len(data))
	if err == nil {
		_, err = w.in.Write(data)
	}
	if err != nil || !w.out.Scan() {
		w.close()
		return result{status: "worker-error"}, nil
	}
	return parseResult(w.name, w.out.Text(), ref)
}

func parseResult(engine, line string, ref reference) (result, error) {
	fields := strings.Fields(line)
	if len(fields) == 1 {
		switch fields[0] {
		case "decode", "sample", "multi", "repeat":
			return result{status: fields[0]}, nil
		}
	}
	if len(fields) != 6 || fields[0] != "ok" {
		return result{}, fmt.Errorf("unexpected %s output: %.120s", engine, line)
	}
	x, ex := strconv.Atoi(fields[1])
	y, ey := strconv.Atoi(fields[2])
	ns, en := strconv.ParseInt(fields[3], 10, 64)
	pixels, ep := hex.DecodeString(fields[5])
	if ex != nil || ey != nil || en != nil || ep != nil || ns <= 0 || len(pixels) != len(ref.pixels) {
		return result{}, fmt.Errorf("invalid %s result", engine)
	}
	r := result{status: "ok", ns: ns, loader: strings.TrimPrefix(fields[4], "VipsForeignLoad")}
	if x != ref.width || y != ref.height {
		r.status = "dimensions"
		return r, nil
	}
	var total, peak, alpha int
	for i, a := range ref.pixels {
		b := pixels[i]
		d := int(max(a, b) - min(a, b))
		total += d
		peak = max(peak, d)
		if i%4 == 3 {
			alpha = max(alpha, d)
		}
	}
	mean := float64(total) / float64(len(pixels))
	r.mae = fmt.Sprintf("%.3f", mean)
	if mean > 4 || peak > 64 || alpha > 8 {
		r.status = "pixels"
	}
	return r, nil
}
