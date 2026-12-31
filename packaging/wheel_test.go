package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestWheel(t *testing.T) {
	for _, tc := range []struct{ cpu, dist, base string }{
		{"x86_64", "sukashi", "sukashi-0.2.0"},
		{"aarch64", "sukashi", "sukashi-0.2.0"},
		{"x86_64", "hokupod-sukashi", "hokupod_sukashi-0.2.0"},
	} {
		t.Run(tc.dist+"-"+tc.cpu, func(t *testing.T) {
			w := wheel{tc.cpu, []byte("fixture"), []byte("go notice"), []byte("unicode notice")}
			name, b, err := w.archive(tc.dist)
			if err != nil {
				t.Fatal(err)
			}
			name2, b2, err := w.archive(tc.dist)
			if err != nil || name != name2 || !bytes.Equal(b, b2) {
				t.Fatal("nondeterministic build")
			}
			tag := "py3-none-linux_" + tc.cpu
			if name != tc.base+"-"+tag+".whl" {
				t.Fatal("wheel name")
			}
			z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
			if err != nil || len(z.File) != 6 {
				t.Fatal("wheel structure")
			}
			info := tc.base + ".dist-info/"
			names := []string{tc.base + ".data/scripts/sukashi", info + "WHEEL", info + "METADATA", info + "licenses/GO-LICENSE.txt", info + "licenses/UNICODE-LICENSE.txt", info + "RECORD"}
			var body [][]byte
			for i, m := range z.File {
				mode := os.FileMode(0644)
				if i == 0 {
					mode = 0755
				}
				if m.Name != names[i] || m.Mode() != mode || m.Method != zip.Store || m.ModifiedDate != 33 || m.ModifiedTime != 0 || len(m.Extra) != 0 {
					t.Fatal("unexpected wheel member")
				}
				f, err := m.Open()
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(f)
				if err != nil || f.Close() != nil {
					t.Fatal("read member")
				}
				body = append(body, raw)
			}
			if !bytes.Equal(body[0], w.binary) || !bytes.Equal(body[3], w.goLicense) || !bytes.Equal(body[4], w.unicodeLicense) {
				t.Fatal("changed input")
			}
			if !bytes.Contains(body[1], []byte("Tag: "+tag+"\n")) {
				t.Fatal("platform tag")
			}
			meta := string(body[2])
			for _, field := range []string{"Name: " + tc.dist, "Version: 0.2.0", "Classifier: Private :: Do Not Upload"} {
				if !strings.Contains(meta, "\n"+field+"\n") {
					t.Fatal("metadata")
				}
			}
			if strings.Contains(meta, "Requires-Dist:") {
				t.Fatal("wheel dependency")
			}
			rows, err := csv.NewReader(bytes.NewReader(body[5])).ReadAll()
			if err != nil || len(rows) != 6 {
				t.Fatal("RECORD rows")
			}
			for i, row := range rows {
				if len(row) != 3 || row[0] != names[i] {
					t.Fatal("RECORD name")
				}
				if i == 5 {
					if row[1] != "" || row[2] != "" {
						t.Fatal("self reference")
					}
					continue
				}
				hash, ok := strings.CutPrefix(row[1], "sha256=")
				decoded, err := base64.RawURLEncoding.DecodeString(hash)
				sum := sha256.Sum256(body[i])
				if !ok || err != nil || !bytes.Equal(decoded, sum[:]) || row[2] != strconv.Itoa(len(body[i])) {
					t.Fatal("RECORD integrity")
				}
			}
		})
	}
}

func TestPrivateBuildLimits(t *testing.T) {
	t.Chdir("..")
	dir := t.TempDir()
	if build("relative") == nil || build(dir) == nil {
		t.Fatal("must create a new absolute directory")
	}
	if linux[0].checkELF([]byte("ordinary")) == nil {
		t.Fatal("wrong format")
	}
	w := wheel{cpu: "x86_64"}
	if _, _, err := w.archive("other"); err == nil {
		t.Fatal("unexpected distribution")
	}
	path := filepath.Join(dir, "sukashi-0.2.0-py3-none-linux_x86_64.whl")
	if err := os.WriteFile(path, []byte("kept"), 0600); err != nil {
		t.Fatal(err)
	}
	if w.write(dir, ".", "sukashi") == nil {
		t.Fatal("overwrote file")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "kept" {
		t.Fatal("destination modified")
	}
}
