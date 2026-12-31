package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func npmContents(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(z)
	if err != nil || z.Close() != nil {
		t.Fatal("invalid gzip")
	}
	files := make(map[string][]byte)
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		name, ok := strings.CutPrefix(h.Name, "package/")
		if _, duplicate := files[name]; duplicate || !ok || h.Typeflag != tar.TypeReg || h.Format != tar.FormatUSTAR ||
			h.Uid != 0 || h.Gid != 0 || h.ModTime.Unix() != 0 {
			t.Fatal("unexpected npm member")
		}
		mode := int64(0644)
		if name == "sukashi" || name == "launcher.cjs" {
			mode = 0755
		}
		if h.Mode != mode {
			t.Fatal("npm mode")
		}
		files[name], err = io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
	}
	return files
}

func TestNPM(t *testing.T) {
	data := map[string][]byte{"amd64": []byte("x64 fixture"), "arm64": []byte("arm64 fixture")}
	build := func() string {
		dir := t.TempDir()
		if err := writeNPM(dir, data, []byte("Go notice"), []byte("Unicode notice")); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(dir, "npm")
	}
	first, second := build(), build()
	entries, err := os.ReadDir(first)
	if err != nil || len(entries) != 3 {
		t.Fatal("expected exactly three npm packages")
	}
	var launcher []byte
	pinned := make(map[string][]byte)
	for _, tc := range []struct{ name, cpu, arch string }{
		{"sukashi-linux-x64", "x64", "amd64"},
		{"sukashi-linux-arm64", "arm64", "arm64"},
		{"sukashi", "", ""},
	} {
		file := "hokupod-" + tc.name + "-0.2.0.tgz"
		raw, err := os.ReadFile(filepath.Join(first, file))
		if err != nil {
			t.Fatal(err)
		}
		again, err := os.ReadFile(filepath.Join(second, file))
		if err != nil || !bytes.Equal(raw, again) {
			t.Fatalf("nondeterministic npm package %s", file)
		}
		members := npmContents(t, raw)
		if len(members) != 4 || string(members["GO-LICENSE.txt"]) != "Go notice" || string(members["UNICODE-LICENSE.txt"]) != "Unicode notice" {
			t.Fatal("npm payload or notices")
		}
		var manifest map[string]any
		if err := json.Unmarshal(members["package.json"], &manifest); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{
			"name": "@hokupod/" + tc.name, "version": "0.2.0", "private": true,
			"os": []any{"linux"}, "cpu": []any{tc.cpu},
		}
		pinned[tc.name+"/package.json"] = members["package.json"]
		if tc.arch == "" {
			want["cpu"] = []any{"x64", "arm64"}
			want["bin"] = map[string]any{"sukashi": "launcher.cjs"}
			want["optionalDependencies"] = map[string]any{
				"@hokupod/sukashi-linux-x64": "0.2.0", "@hokupod/sukashi-linux-arm64": "0.2.0",
			}
			launcher = members["launcher.cjs"]
		} else {
			if !bytes.Equal(members["sukashi"], data[tc.arch]) {
				t.Fatal("changed or misrouted binary")
			}
			pinned[tc.name+"/sukashi"] = members["sukashi"]
		}
		if !reflect.DeepEqual(manifest, want) {
			t.Fatalf("unexpected metadata in %s", file)
		}
	}
	if !bytes.HasPrefix(launcher, []byte("#!/usr/bin/env node\n")) {
		t.Fatal("missing launcher")
	}
	wantPins := make(map[string]map[string]any)
	for file, contents := range pinned {
		wantPins[file] = map[string]any{"bytes": len(contents), "sha256": fmt.Sprintf("%x", sha256.Sum256(contents))}
	}
	index, err := json.Marshal(wantPins)
	if err != nil || !bytes.Contains(launcher, index) {
		t.Fatal("launcher pins do not match the package files")
	}
}

func TestNPMBuildLimits(t *testing.T) {
	notice := []byte("notice")
	data := map[string][]byte{"amd64": []byte("first"), "arm64": []byte("second")}
	dir := t.TempDir()
	for _, bad := range []map[string][]byte{
		{"amd64": data["amd64"]},
		{"amd64": data["amd64"], "arm64": nil},
		{"amd64": data["amd64"], "arm64": data["arm64"], "other": data["amd64"]},
	} {
		if writeNPM(dir, bad, notice, notice) == nil {
			t.Fatal("accepted incomplete or unexpected target set")
		}
	}
	if writeNPM(dir, data, nil, notice) == nil || writeNPM(dir, data, notice, nil) == nil {
		t.Fatal("missing notice")
	}
	if err := writeNPM(dir, data, notice, notice); err != nil {
		t.Fatal(err)
	}
	if writeNPM(dir, data, notice, notice) == nil {
		t.Fatal("reused output directory")
	}
}
