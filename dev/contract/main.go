//go:build linux && (amd64 || arm64) && !android

// Command contract checks verified development binaries on synthetic data only.
// Its expected bytes are built from the published grammar, independently of
// the scanner, the generated tables and the production JSON serializer.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type failure struct {
	label string
	index []int
}

// Unwind temporary directories on failure. Never log paths, process output or
// errors originating in the OS, scanner or fixtures.
func require(ok bool, label string, index ...int) {
	if !ok {
		panic(failure{label, index})
	}
}

func main() {
	defer func() {
		if problem := recover(); problem != nil {
			if f, ok := problem.(failure); ok {
				fmt.Fprintln(os.Stderr, "FAIL contract", f.label, f.index)
			} else {
				fmt.Fprintln(os.Stderr, "FAIL contract internal")
			}
			os.Exit(1)
		}
	}()
	require(len(os.Args) == 4 || len(os.Args) == 5, "arguments")
	for i, path := range os.Args[1:] {
		require(filepath.IsAbs(path), "absolute_path", i)
	}
	tool := schemas(os.Args[1])
	bounds(tool)
	verifyObserver(os.Args[2])
	fixtures(os.Args[3:], tool)
}

// Compare a byte stream without retaining any unexpected output.
type match struct {
	left string
	bad  bool
}

func (m *match) Write(p []byte) (int, error) {
	for i, b := range p {
		if i >= len(m.left) || b != m.left[i] {
			m.bad = true
			m.left = m.left[i:]
			return i, errors.New("output mismatch")
		}
	}
	m.left = m.left[len(p):]
	return len(p), nil
}

func workspace() string {
	tmp, err := os.MkdirTemp("", "sukashi-contract-")
	require(err == nil, "workspace")
	dir, err := filepath.EvalSymlinks(tmp)
	require(err == nil && filepath.IsAbs(dir), "workspace_path")
	return dir
}

func execute(label string, index int, exe, in, want string, exit int, args ...string) {
	dir := workspace()
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, stderr := &match{left: want}, &match{}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "TMPDIR=" + dir, "LC_ALL=C.UTF-8"}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(in), out, stderr
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	var status *exec.ExitError
	require(ctx.Err() == nil && (err == nil || errors.As(err, &status)) &&
		cmd.ProcessState.ExitCode() == exit && !stderr.bad && !out.bad && out.left == "",
		label, index, 1+strings.Count(want[:len(want)-len(out.left)], "\n"))
}
