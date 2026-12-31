// Command packaging builds private Linux artifacts from this verified source tree.
package main

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const version = "0.2.0"

type target struct {
	arch, tag, dir string
	machine        elf.Machine
}

var linux = [...]target{
	{"amd64", "x86_64", "dist", elf.EM_X86_64},
	{"arm64", "aarch64", "dist/linux-arm64", elf.EM_AARCH64},
}

func (t target) checkELF(data []byte) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer f.Close()
	if f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB || f.Type != elf.ET_EXEC || f.Machine != t.machine {
		return errors.New("unexpected executable format or CPU")
	}
	load := false
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_INTERP, elf.PT_DYNAMIC:
			return errors.New("dynamic executable")
		case elf.PT_LOAD:
			load = true
		}
	}
	if !load {
		return errors.New("no loadable segment")
	}
	return nil
}

func (t target) compile(dir string) ([]byte, error) {
	path := filepath.Join(dir, "sukashi")
	goRoot := runtime.GOROOT()
	if !filepath.IsAbs(goRoot) {
		return nil, errors.New("a trusted local Go toolchain is required")
	}
	cmd := exec.Command(filepath.Join(goRoot, "bin/go"), "build", "-buildvcs=false", "-trimpath", "-pgo=off", "-ldflags=-s -w -buildid=", "-o", path, "./cmd/sukashi")
	cmd.Stderr = os.Stderr
	cmd.Env = []string{
		"PATH=/usr/bin:/bin", "HOME=" + os.Getenv("HOME"), "TMPDIR=" + os.TempDir(),
		"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off",
		"CGO_ENABLED=0", "GOOS=linux", "GOARCH=" + t.arch, "GOAMD64=v1", "GOARM64=v8.0",
	}
	for _, k := range []string{"GOCACHE", "GOPATH", "GOMAXPROCS"} {
		if v := os.Getenv(k); v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	if err := cmd.Run(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return data, t.checkELF(data)
}

func build(dest string) error {
	if !filepath.IsAbs(dest) || filepath.Clean(dest) != dest {
		return errors.New("choose a new absolute output directory")
	}
	v, err := os.ReadFile("VERSION")
	if err != nil || string(v) != version+"\n" {
		return errors.New("expected verified sukashi source root")
	}
	goLicense, err := os.ReadFile("packaging/GO-LICENSE.txt")
	if err != nil {
		return err
	}
	unicodeLicense, err := os.ReadFile("ucd/LICENSE.txt")
	if err != nil {
		return err
	}
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	binaries := make(map[string][]byte, len(linux))
	for _, t := range linux {
		dir := filepath.Join(dest, t.dir)
		if err := os.Mkdir(dir, 0700); err != nil {
			return err
		}
		data, err := t.compile(dir)
		if err != nil {
			return err
		}
		binaries[t.arch] = data
		fmt.Printf("%x  %s/sukashi\n", sha256.Sum256(data), t.dir)
		w := wheel{t.tag, data, goLicense, unicodeLicense}
		if err := w.write(dest, t.dir, "sukashi"); err != nil {
			return err
		}
		if t.arch == "amd64" {
			const example = "example-wheel/linux-x86_64"
			if err := os.MkdirAll(filepath.Join(dest, example), 0700); err != nil {
				return err
			}
			if err := w.write(dest, example, "hokupod-sukashi"); err != nil {
				return err
			}
		}
	}
	return writeNPM(dest, binaries, goLicense, unicodeLicense)
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: packaging NEW_ABSOLUTE_DIRECTORY")
		os.Exit(2)
	}
	if err := build(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
