package main

import (
	"strings"
	"testing"
)

const row = "BenchmarkEncode/gif 5 100 ns/op 10 encoded-B/op 50 B/op 0 allocs/op\n"

func TestReport(t *testing.T) {
	read := func(s string) run {
		r, err := parse(strings.NewReader(s + "PASS\n"))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	base := read(row + row + strings.Replace(row, "100", "800", 1))
	for _, tc := range []struct {
		from, to string
		bad      bool
	}{
		{"100", "115", false}, {"100", "116", true}, {"50 B", "53 B", true}, {"0 allocs", "1 allocs", true}, {"10 encoded", "11 encoded", true}, {"gif", "png", true},
	} {
		got, bad, err := report(base, read(strings.Replace(row, tc.from, tc.to, 1)), []float64{15, 5, 5, 5})
		if err != nil || bad != tc.bad || !strings.Contains(got, "Encode/gif") {
			t.Fatal(tc, got, err)
		}
	}
}
func TestRejectInvalid(t *testing.T) {
	for _, s := range []string{row, "PASS\n", strings.Replace(row, "100", "NaN", 1) + "PASS\n", strings.Replace(row, "encoded-B/op", "other", 1) + "PASS\n"} {
		if _, err := parse(strings.NewReader(s)); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestAlternatingRuns(t *testing.T) {
	pass := "goos: linux\ngoarch: amd64\ncpu: testing\n" + row + "PASS\n"
	got, err := parse(strings.NewReader(pass + pass))
	if err != nil || len(got.cases["Encode/gif"]["ns/op"]) != 2 || strings.Count(got.host, "cpu:") != 1 {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range []string{pass + row, pass + strings.Replace(pass, "linux", "other", 1)} {
		if _, err := parse(strings.NewReader(bad)); err == nil {
			t.Error("accepted incompatible or interrupted second pass")
		}
	}
}
