package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunKeepsFlagsLocal(t *testing.T) {
	input := ppmInput(t)
	for i := range 4 {
		t.Run(string(rune('a'+i)), func(t *testing.T) {
			t.Parallel()
			output := filepath.Join(t.TempDir(), "out.png")
			var stdout, stderr bytes.Buffer
			if code := run("picsetgo", []string{"-info-json", "-o", output, input}, &stdout, &stderr); code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), `"format": "ppm"`) {
				t.Fatalf("info: exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
			}
			if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("info wrote output: %v", err)
			}
			stdout.Reset()
			stderr.Reset()
			if code := run("picsetgo", []string{"-o", output, input}, &stdout, &stderr); code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "wrote "+output) {
				t.Fatalf("convert: exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
			}
			data, err := os.ReadFile(output)
			if err != nil || !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
				t.Fatalf("conversion did not write PNG: %v", err)
			}
		})
	}
}

func TestRunFlagErrorsAndHelp(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		code    int
		message string
	}{
		{[]string{"-h"}, 0, "Usage of custom-picsetgo:"},
		{[]string{"-help"}, 0, "Usage of custom-picsetgo:"},
		{[]string{"-unknown"}, 2, "flag provided but not defined"},
		{[]string{"-o"}, 2, "flag needs an argument"},
		{[]string{"-info=invalid"}, 2, "invalid boolean value"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run("custom-picsetgo", tc.args, &stdout, &stderr)
			if code != tc.code || stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.message) {
				t.Fatalf("exit=%d stdout=%s stderr=%s", code, &stdout, &stderr)
			}
		})
	}
}

type failedCLIOutput struct{}

func (failedCLIOutput) Write([]byte) (int, error) {
	return 0, errors.New("output unavailable")
}

func TestRunJSONWriterFailure(t *testing.T) {
	input := ppmInput(t)
	for _, args := range [][]string{{"-formats-json"}, {"-export-formats-json"}, {"-info-json", input}} {
		t.Run(args[0], func(t *testing.T) {
			var stderr bytes.Buffer
			code := run("picsetgo", args, failedCLIOutput{}, &stderr)
			if code != 1 || stderr.String() != "error: output unavailable\n" {
				t.Fatalf("exit=%d stderr=%s", code, &stderr)
			}
		})
	}
}
