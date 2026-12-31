package main

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/hokupod/sukashi/packagewire"
	"github.com/hokupod/sukashi/report"
)

type broken struct{ short bool }

func (b broken) Write(p []byte) (int, error) {
	if b.short {
		return len(p) - 1, nil
	}
	return 0, errors.New("must never appear")
}
func TestUsageIsClosed(t *testing.T) {
	for _, a := range [][]string{nil, {"--help"}, {"--unknown", "SECRET"}, {"--", "."}, {"--", "/", "EXTRA"}, {"--", "/", "--human", "PRIVATE"}} {
		var b bytes.Buffer
		code := run(a, &b)
		r, e := report.Check(b.Bytes(), code)
		if e != nil || code != 2 || r.Records[0].Kind != "usage" || bytes.Contains(b.Bytes(), []byte("SECRET")) {
			t.Fatal("usage")
		}
	}
}
func TestOutputFailure(t *testing.T) {
	p := t.TempDir() + "/file"
	if err := os.WriteFile(p, []byte("ordinary"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, short := range []bool{true, false} {
		if run([]string{"--", p}, broken{short}) != 2 {
			t.Fatal("bad write")
		}
	}
}

func TestBothViews(t *testing.T) {
	p := t.TempDir() + "/ordinary"
	if err := os.WriteFile(p, []byte("abc\u3000"), 0600); err != nil {
		t.Fatal(err)
	}
	wire, exit := render([]string{"--", p})
	if bytes.Contains(wire, []byte("unsupported_platform")) {
		t.Skip("unsupported platform")
	}
	if _, e := report.Check(wire, 1); e != nil || exit != 1 {
		t.Fatal("machine view")
	}
	out, exit := render([]string{"--human", "--", p})
	if exit != 1 || bytes.Contains(out, []byte("ordinary")) || !bytes.Contains(out, []byte("content context space")) {
		t.Fatal("human view")
	}
}

func TestPackageUsageIsClosed(t *testing.T) {
	for _, args := range [][]string{{"package"}, {"package", "other"}, {"package", "--", "relative"}} {
		var out bytes.Buffer
		code := run(args, &out)
		r, err := packagewire.Check(out.Bytes(), code)
		if err != nil || code != 2 || r.Error == "internal" || bytes.Contains(out.Bytes(), []byte("relative")) {
			t.Fatal("package failure")
		}
	}
	for _, short := range []bool{false, true} {
		if run([]string{"package"}, broken{short}) != 2 {
			t.Fatal("package write failure")
		}
	}
}
