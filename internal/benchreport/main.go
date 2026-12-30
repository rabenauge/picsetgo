// Command benchreport compares repeated measurements from internal/benchmarks.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

var units = []string{"ns/op", "B/op", "allocs/op", "encoded-B/op"}

type sample map[string][]float64
type run struct {
	host  string
	cases map[string]sample
}

func parse(r io.Reader) (run, error) {
	out := run{cases: make(map[string]sample)}
	scan := bufio.NewScanner(r)
	passed := false
	header := map[string]string{}
	for scan.Scan() {
		line := scan.Text()
		if strings.HasPrefix(line, "goos:") || strings.HasPrefix(line, "goarch:") || strings.HasPrefix(line, "cpu:") {
			key, _, _ := strings.Cut(line, ":")
			if prior, ok := header[key]; ok {
				if prior != line {
					return out, errors.New("different benchmark environments within one run")
				}
				continue
			}
			header[key] = line
			out.host += strings.TrimSpace(line) + " "
		}
		if line == "PASS" {
			passed = true
		}
		if !strings.HasPrefix(line, "Benchmark") {
			continue
		}
		passed = false
		f := strings.Fields(line)
		if len(f) < 8 || len(f)%2 != 0 {
			return out, fmt.Errorf("invalid benchmark line %q", line)
		}
		name := strings.TrimPrefix(f[0], "Benchmark")
		n, err := strconv.Atoi(f[1])
		if err != nil || n <= 0 {
			return out, fmt.Errorf("invalid iteration count for %s", name)
		}
		m := out.cases[name]
		if m == nil {
			m = sample{}
			out.cases[name] = m
		}
		seen := map[string]bool{}
		for i := 2; i < len(f); i += 2 {
			v, err := strconv.ParseFloat(f[i], 64)
			unit := f[i+1]
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || seen[unit] {
				return out, fmt.Errorf("invalid %s in %s", unit, name)
			}
			seen[unit] = true
			m[unit] = append(m[unit], v)
		}
		for _, u := range units {
			if u == "encoded-B/op" && !strings.HasPrefix(name, "Encode/") {
				continue
			}
			if !seen[u] {
				return out, fmt.Errorf("missing %s in %s", u, name)
			}
		}
	}
	if err := scan.Err(); err != nil {
		return out, err
	}
	if !passed || len(out.cases) == 0 {
		return out, errors.New("no benchmarks or incomplete run")
	}
	return out, nil
}

func median(v []float64) float64 {
	slices.Sort(v)
	return (v[len(v)/2] + v[(len(v)-1)/2]) / 2
}

func report(base, current run, limits []float64) (string, bool, error) {
	if base.host != current.host {
		return "", false, fmt.Errorf("different benchmark environments: %s vs %s", base.host, current.host)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# PicSetGo benchmark comparison\n\n%s\n\n", strings.TrimSpace(current.host))
	fmt.Fprintf(&b, "Median per operation, baseline → current. Bold values exceed the allowed increases of %.1f%% time, %.1f%% bytes, %.1f%% allocations and %.1f%% output size.\n\n", limits[0], limits[1], limits[2], limits[3])
	fmt.Fprintln(&b, "| Case | Runs | ns/op | B/op | allocs/op | encoded-B/op | Result |\n|---|---:|---:|---:|---:|---:|---|")
	regressions, missing, matched := 0, 0, 0
	names := maps.Clone(base.cases)
	maps.Copy(names, current.cases)
	for _, name := range slices.Sorted(maps.Keys(names)) {
		old, now := base.cases[name], current.cases[name]
		fmt.Fprintf(&b, "| %s | %d → %d |", name, len(old["ns/op"]), len(now["ns/op"]))
		status := "OK"
		if old == nil {
			status = "New"
		} else if now == nil {
			status = "Missing"
			missing++
		} else {
			matched++
		}
		for i, u := range units {
			if len(old[u]) == 0 || len(now[u]) == 0 {
				fmt.Fprint(&b, " — |")
				continue
			}
			a, z := median(old[u]), median(now[u])
			cell := strconv.FormatFloat(a, 'f', -1, 64) + " → " + strconv.FormatFloat(z, 'f', -1, 64)
			if a > 0 {
				cell += fmt.Sprintf(" (%+.1f%%)", (z-a)*100/a)
			}
			if (z-a)*100 > a*limits[i] {
				status = "Regression"
				cell = "**" + cell + "**"
			}
			fmt.Fprintf(&b, " %s |", cell)
		}
		if status == "Regression" {
			regressions++
		}
		fmt.Fprintf(&b, " %s |\n", status)
	}
	fmt.Fprintf(&b, "\n%d matched, %d regressed, %d missing.\n", matched, regressions, missing)
	return b.String(), regressions+missing > 0, nil
}

func read(path string) (run, error) {
	f, err := os.Open(path)
	if err != nil {
		return run{}, err
	}
	defer f.Close()
	v, err := parse(f)
	if err != nil {
		return run{}, fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

func main() {
	limits := []float64{15, 5, 5, 5}
	for i, name := range []string{"time", "bytes", "allocs", "size"} {
		flag.Float64Var(&limits[i], name, limits[i], "allowed increase in percent")
	}
	out := flag.String("out", "", "write Markdown to this path")
	check := flag.Bool("check", false, "fail on regressions or missing cases")
	flag.Parse()
	fail := func(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(2) }
	if flag.NArg() < 1 || flag.NArg() > 2 {
		fail(errors.New("usage: benchreport [flags] baseline [current]"))
	}
	for _, v := range limits {
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			fail(errors.New("tolerances must be finite and nonnegative"))
		}
	}
	base, err := read(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	if flag.NArg() == 1 {
		return
	}
	current, err := read(flag.Arg(1))
	if err != nil {
		fail(err)
	}
	md, bad, err := report(base, current, limits)
	if err != nil {
		fail(err)
	}
	if *out != "" {
		if err := os.WriteFile(*out, []byte(md), 0644); err != nil {
			fail(err)
		}
	}
	if _, err := fmt.Print(md); err != nil {
		fail(err)
	}
	if bad && *check {
		os.Exit(1)
	}
}
