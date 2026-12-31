package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

// Compare while reading. Never save or echo the child output.
type exact struct {
	left     []byte
	mismatch bool
}

func (w *exact) Write(p []byte) (int, error) {
	if !bytes.HasPrefix(w.left, p) {
		w.mismatch = true
		return 0, errors.New("output mismatch")
	}
	w.left = w.left[len(p):]
	return len(p), nil
}

func (w *exact) complete() bool { return !w.mismatch && len(w.left) == 0 }

func check(exe string, want []byte, code int, args ...string) bool {
	dir, err := os.MkdirTemp("", "reference-child-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PATH=/usr/bin:/bin", "LC_ALL=C.UTF-8"}
	cmd.WaitDelay = time.Second
	out, stderr := exact{left: want}, exact{}
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		var status *exec.ExitError
		if !errors.As(err, &status) || status.ExitCode() != code {
			return false
		}
	} else if code != 0 {
		return false
	}
	return ctx.Err() == nil && out.complete() && stderr.complete()
}
