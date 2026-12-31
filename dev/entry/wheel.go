//go:build linux && (amd64 || arm64) && !android

package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// This is a layout check on already authenticated files, not authentication.
// In particular the scanner is explicitly trusted before comparing its bytes.
func verifyWheel(src, bin, wheel string, alias bool) string {
	dist := "sukashi"
	if alias {
		dist = "hokupod-sukashi"
		files, err := os.ReadDir(filepath.Dir(wheel))
		require(err == nil && len(files) == 1 && files[0].Name() == filepath.Base(wheel), "isolated-alias")
	}
	machine, arch := elf.EM_X86_64, "x86_64"
	if runtime.GOARCH == "arm64" {
		machine, arch = elf.EM_AARCH64, "aarch64"
	}
	require(runtime.GOARCH == "amd64" || runtime.GOARCH == "arm64", "host-arch")
	tag := "py3-none-linux_" + arch
	base := strings.ReplaceAll(dist, "-", "_") + "-0.2.0"
	info := base + ".dist-info/"
	require(filepath.Base(wheel) == base+"-"+tag+".whl", "wheel-name")
	for _, p := range []string{bin, wheel} {
		stat, err := os.Lstat(p)
		require(err == nil && stat.Mode().IsRegular() && stat.Size() <= 32<<20, "regular-file")
	}
	read := func(p string) []byte {
		raw, err := os.ReadFile(p)
		require(err == nil, "wheel-input")
		return raw
	}
	native := read(bin)
	exe, err := elf.NewFile(bytes.NewReader(native))
	require(err == nil && exe.Type == elf.ET_EXEC && exe.Machine == machine, "native-executable")
	for _, prog := range exe.Progs {
		require(prog.Type != elf.PT_DYNAMIC && prog.Type != elf.PT_INTERP, "static-executable")
	}
	expected := []struct {
		name string
		data []byte
	}{
		{base + ".data/scripts/sukashi", native},
		{info + "WHEEL", []byte("Wheel-Version: 1.0\nGenerator: sukashi\nRoot-Is-Purelib: false\nTag: " + tag + "\n\n")},
		{info + "METADATA", []byte("Metadata-Version: 2.4\nName: " + dist + "\nVersion: 0.2.0\n" +
			"Summary: Private offline Unicode review prototype\nClassifier: Private :: Do Not Upload\n" +
			"License-File: GO-LICENSE.txt\nLicense-File: UNICODE-LICENSE.txt\n\n")},
		{info + "licenses/GO-LICENSE.txt", read(filepath.Join(src, "packaging/GO-LICENSE.txt"))},
		{info + "licenses/UNICODE-LICENSE.txt", read(filepath.Join(src, "ucd/LICENSE.txt"))},
		{info + "RECORD", nil},
	}
	z, err := zip.OpenReader(wheel)
	require(err == nil, "wheel-open")
	defer z.Close()
	require(len(z.File) == len(expected), "wheel-count")
	var record strings.Builder
	for i, want := range expected {
		file := z.File[i]
		mode := os.FileMode(0644)
		if i == 0 {
			mode = 0755
		}
		if i == len(expected)-1 {
			want.data = []byte(record.String() + want.name + ",,\n")
		} else {
			sum := sha256.Sum256(want.data)
			fmt.Fprintf(&record, "%s,sha256=%s,%d\n", want.name, base64.RawURLEncoding.EncodeToString(sum[:]), len(want.data))
		}
		require(file.Name == want.name && file.Mode() == mode && file.Method == zip.Store &&
			file.UncompressedSize64 == uint64(len(want.data)), "wheel-member")
		r, err := file.Open()
		require(err == nil, "wheel-read")
		got, err := io.ReadAll(io.LimitReader(r, int64(len(want.data))+1))
		require(r.Close() == nil && err == nil && bytes.Equal(got, want.data), "wheel-bytes")
	}
	return dist
}
