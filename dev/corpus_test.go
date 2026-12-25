// Package dev holds the corpora used while developing, and the checks that keep them honest.
//
// The loader lives in the main package, so these tests drive the real -check-corpus command
// against the folders in this directory: the sample corpus must load, the broken one must not.
// The broken corpus is a fixture on purpose - it is never shipped and never served.
package dev

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// binary is the app built once for these tests.
var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "kaagada-check")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, "kcet")
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "go build: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// check runs -check-corpus over one corpus folder and returns the exit code and the output.
func check(t *testing.T, dir string) (int, string) {
	t.Helper()
	cmd := exec.Command(binary, "-check-corpus", "-corpus", dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode(), string(out)
		}
		t.Fatalf("running %s: %v", binary, err)
	}
	return 0, string(out)
}

// The sample corpus carries the sample KCET and the synthetic demo exam, so a contributor can
// try a second exam beside KCET without touching the shipped corpus.
func TestSampleCorpusLoads(t *testing.T) {
	code, out := check(t, "sample-corpus")
	if code != 0 {
		t.Fatalf("-check-corpus exited %d, want 0:\n%s", code, out)
	}
	for _, want := range []string{"kcet:", "demo-exam:"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not mention %s:\n%s", want, out)
		}
	}
}

// The broken corpus has a question whose accepted option is out of range. The loader must stop.
func TestBrokenCorpusIsRejected(t *testing.T) {
	code, out := check(t, "broken-corpus")
	if code != 1 {
		t.Fatalf("-check-corpus exited %d, want 1:\n%s", code, out)
	}
	if !strings.Contains(out, "invalid or duplicate accepted option 2") {
		t.Errorf("output does not carry the loader's error:\n%s", out)
	}
}
