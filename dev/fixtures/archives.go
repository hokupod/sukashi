// Package fixtures makes short, non-executing examples for development only.
package fixtures

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
)

type File struct{ Name, Text string }

func must(err error) {
	if err != nil {
		panic("fixture generation failed")
	}
}

func ZIP(files ...File) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := z.Create(f.Name)
		must(err)
		_, err = w.Write([]byte(f.Text))
		must(err)
	}
	must(z.Close())
	return buf.Bytes()
}

func TGZ(files ...File) []byte {
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	for _, f := range files {
		must(w.WriteHeader(&tar.Header{Name: f.Name, Mode: 0644, Size: int64(len(f.Text)), Format: tar.FormatUSTAR}))
		_, err := w.Write([]byte(f.Text))
		must(err)
	}
	must(w.Close())
	must(z.Close())
	return buf.Bytes()
}

const Manifest = `{"name":"sukashi-sample","version":"1.0.0"}`
const WheelName = "sukashi_sample-1.0.0-py3-none-any.whl"
const Info = "sukashi_sample-1.0.0.dist-info/"

func NPM(text string) []byte {
	return TGZ(File{"package/package.json", Manifest}, File{"package/notes.txt", text})
}

func NPMLock(data []byte) []byte {
	sum := sha512.Sum512(data)
	return []byte(fmt.Sprintf(`{"name":"project","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{"":{"name":"project","version":"1.0.0","dependencies":{"sukashi-sample":"1.0.0"}},"node_modules/sukashi-sample":{"version":"1.0.0","resolved":"https://registry.npmjs.org/sukashi-sample/-/sukashi-sample-1.0.0.tgz","integrity":"sha512-%s"}}}`, base64.StdEncoding.EncodeToString(sum[:])))
}

func WheelFiles(note File) []File {
	files := []File{note,
		{Info + "METADATA", "Metadata-Version: 2.4\nName: sukashi-sample\nVersion: 1.0.0\n\n"},
		{Info + "WHEEL", "Wheel-Version: 1.0\nGenerator: fixture\nRoot-Is-Purelib: true\nTag: py3-none-any\n"},
	}
	var records bytes.Buffer
	for _, f := range files {
		sum := sha256.Sum256([]byte(f.Text))
		fmt.Fprintf(&records, "%s,sha256=%s,%d\n", f.Name, base64.RawURLEncoding.EncodeToString(sum[:]), len(f.Text))
	}
	records.WriteString(Info + "RECORD,,\n")
	return append(files, File{Info + "RECORD", records.String()})
}

func Wheel(text string) []byte {
	return ZIP(WheelFiles(File{"sukashi_sample/notes.txt", text})...)
}

func UVLock(data []byte) []byte {
	return []byte(fmt.Sprintf(`version = 1
revision = 3
requires-python = ">=3.11"

[[package]]
name = "sukashi-sample"
version = "1.0.0"
source = { registry = "https://pypi.org/simple" }
wheels = [
    { url = "https://files.pythonhosted.org/packages/ab/cd/%s", hash = "sha256:%x", size = %d },
]
`, WheelName, sha256.Sum256(data), len(data)))
}
