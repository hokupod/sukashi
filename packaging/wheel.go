package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
)

type wheel struct {
	cpu                               string
	binary, goLicense, unicodeLicense []byte
}
type member struct {
	name string
	body []byte
	mode os.FileMode
}

func (w wheel) archive(dist string) (string, []byte, error) {
	if dist != "sukashi" && dist != "hokupod-sukashi" {
		return "", nil, errors.New("unknown private distribution")
	}
	prefix := strings.ReplaceAll(dist, "-", "_") + "-" + version
	info := prefix + ".dist-info/"
	tag := "py3-none-linux_" + w.cpu
	files := []member{
		{prefix + ".data/scripts/sukashi", w.binary, 0755},
		{info + "WHEEL", []byte("Wheel-Version: 1.0\nGenerator: sukashi\nRoot-Is-Purelib: false\nTag: " + tag + "\n\n"), 0644},
		{info + "METADATA", []byte("Metadata-Version: 2.4\nName: " + dist + "\nVersion: " + version + "\n" +
			"Summary: Private offline Unicode review prototype\nClassifier: Private :: Do Not Upload\n" +
			"License-File: GO-LICENSE.txt\nLicense-File: UNICODE-LICENSE.txt\n\n"), 0644},
		{info + "licenses/GO-LICENSE.txt", w.goLicense, 0644},
		{info + "licenses/UNICODE-LICENSE.txt", w.unicodeLicense, 0644},
	}
	var record strings.Builder
	for _, f := range files {
		digest := sha256.Sum256(f.body)
		fmt.Fprintf(&record, "%s,sha256=%s,%d\n", f.name, base64.RawURLEncoding.EncodeToString(digest[:]), len(f.body))
	}
	record.WriteString(info + "RECORD,,\n")
	files = append(files, member{info + "RECORD", []byte(record.String()), 0644})

	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, f := range files {
		// Fixed DOS epoch, Unix modes and known sizes keep the wheel reproducible.
		n := uint64(len(f.body))
		h := &zip.FileHeader{Name: f.name, Method: zip.Store, ModifiedDate: 33, ReaderVersion: 20, CreatorVersion: 20,
			CRC32: crc32.ChecksumIEEE(f.body), CompressedSize64: n, UncompressedSize64: n}
		h.SetMode(f.mode)
		dst, err := z.CreateRaw(h)
		if err != nil {
			return "", nil, err
		}
		if _, err = dst.Write(f.body); err != nil {
			return "", nil, err
		}
	}
	if err := z.Close(); err != nil {
		return "", nil, err
	}
	return prefix + "-" + tag + ".whl", buf.Bytes(), nil
}

func (w wheel) write(dest, dir, dist string) error {
	name, raw, err := w.archive(dist)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(filepath.Join(dest, path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	fmt.Printf("%x  %s\n", sha256.Sum256(raw), path)
	return nil
}
