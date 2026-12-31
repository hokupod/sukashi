//go:build linux && amd64 && sukashi_bun

// Package buncheck runs opt-in, local integration tests from a trusted, offline host.
package buncheck

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// These are the exact Linux x64 Bun 1.5.0 and sukashi 0.2.0 builds under test.
const (
	bunHash = "323303f7f3d43ff465f76d452a6a3a4a95c1493f76a4441b3f819f9a4e197f63"
	cliHash = "79a704efc100985972d68e17dc7e68178be56b377174f7c866eb672f6cb39391"
)

type host struct {
	bun, cli, artifacts string
}

func fixedFile(t *testing.T, path, digest string) {
	t.Helper()
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm()&0022 != 0 {
		t.Fatal("expected a protected regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal("file unavailable")
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil || hex.EncodeToString(hash.Sum(nil)) != digest {
		t.Fatal("pinned file mismatch")
	}
}

func trustedHost(t *testing.T) host {
	t.Helper()
	bin, artifacts := os.Getenv("SUKASHI_BUN_DIR"), os.Getenv("SUKASHI_ARTIFACTS")
	if !filepath.IsAbs(bin) || !filepath.IsAbs(artifacts) {
		t.Fatal("set SUKASHI_BUN_DIR and SUKASHI_ARTIFACTS to trusted absolute paths")
	}
	h := host{filepath.Join(bin, "bun"), filepath.Join(artifacts, "dist", "sukashi"), artifacts}
	fixedFile(t, h.bun, bunHash)
	fixedFile(t, h.cli, cliHash)
	return h
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal("fixture unavailable")
	}
	return b
}

func stage(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if os.WriteFile(path, data, 0400) != nil {
		t.Fatal("cannot stage fixture")
	}
	return path
}

func workspace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, part := range []string{"home", "cache", "config", "tmp", "install"} {
		if os.Mkdir(filepath.Join(dir, part), 0700) != nil {
			t.Fatal("cannot isolate test state")
		}
	}
	return dir
}

type capture struct {
	data     bytes.Buffer
	overflow bool
}

func (c *capture) Write(p []byte) (int, error) {
	if c.data.Len()+len(p) > 32<<10 {
		c.overflow = true
		return 0, errors.New("fixture output exceeded limit")
	}
	return c.data.Write(p)
}

type observation struct {
	code      int
	out, diag []byte
}

func run(t *testing.T, dir, file string, args ...string) observation {
	t.Helper()
	return runWithCache(t, dir, filepath.Join(dir, "cache"), file, args...)
}

func runWithCache(t *testing.T, dir, cache, file string, args ...string) observation {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, file, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = []string{
		"PATH=/usr/bin:/bin", "HOME=" + dir + "/home", "TMPDIR=" + dir + "/tmp",
		"XDG_CACHE_HOME=" + dir + "/cache", "XDG_CONFIG_HOME=" + dir + "/config",
		"BUN_INSTALL=" + dir + "/install", "BUN_INSTALL_CACHE_DIR=" + cache,
		"BUN_CONFIG_NO_TELEMETRY=1", "BUN_RUNTIME_TRANSPILER_CACHE_PATH=0",
		"npm_config_offline=true", "npm_config_ignore_scripts=true",
		"CI=1", "NO_COLOR=1", "DO_NOT_TRACK=1",
	}
	var out, diag capture
	cmd.Stdout, cmd.Stderr = &out, &diag
	err := cmd.Run()
	var exit *exec.ExitError
	if out.overflow || diag.overflow || ctx.Err() != nil || err != nil && (!errors.As(err, &exit) || exit.ExitCode() < 1) {
		t.Fatal("local command failed")
	}
	return observation{cmd.ProcessState.ExitCode(), out.data.Bytes(), diag.data.Bytes()}
}

func (h host) install(t *testing.T, dir string) observation {
	t.Helper()
	return run(t, dir, h.bun, "install", "--offline", "--ignore-scripts", "--no-env-file", "--backend", "copyfile", "--no-save")
}
