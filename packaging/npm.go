package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed launcher.cjs
var npmLauncher []byte

type npmManifest struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Private              bool              `json:"private"`
	OS                   []string          `json:"os"`
	CPU                  []string          `json:"cpu"`
	Bin                  map[string]string `json:"bin,omitempty"`
	OptionalDependencies map[string]string `json:"optionalDependencies,omitempty"`
}

type npmPin struct {
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func writeNPM(dest string, binaries map[string][]byte, goLicense, unicodeLicense []byte) error {
	if len(binaries) != 2 || len(binaries["amd64"]) == 0 || len(binaries["arm64"]) == 0 ||
		len(goLicense) == 0 || len(unicodeLicense) == 0 {
		return errors.New("expected both Linux builds and notices")
	}
	const marker = `"__SUKASHI_PINS__"`
	if bytes.Count(npmLauncher, []byte(marker)) != 1 {
		return errors.New("invalid npm launcher template")
	}
	if err := os.Mkdir(filepath.Join(dest, "npm"), 0700); err != nil {
		return err
	}
	pins := make(map[string]npmPin)
	write := func(meta npmManifest, program member) error {
		meta.Version, meta.Private, meta.OS = version, true, []string{"linux"}
		raw, err := json.Marshal(meta)
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(meta.Name, "@hokupod/")
		pin := func(file string, data []byte) {
			pins[name+"/"+file] = npmPin{len(data), fmt.Sprintf("%x", sha256.Sum256(data))}
		}
		pin("package.json", raw)
		if meta.Bin == nil {
			pin(program.name, program.body)
		} else {
			index, err := json.Marshal(pins)
			if err != nil {
				return err
			}
			program.body = bytes.Replace(npmLauncher, []byte(marker), index, 1)
		}
		path := filepath.Join("npm", "hokupod-"+name+"-"+version+".tgz")
		return writeTGZ(dest, path, []member{
			{"package.json", raw, 0644}, program,
			{"GO-LICENSE.txt", goLicense, 0644},
			{"UNICODE-LICENSE.txt", unicodeLicense, 0644},
		})
	}

	launcher := npmManifest{
		Name:                 "@hokupod/sukashi",
		Bin:                  map[string]string{"sukashi": "launcher.cjs"},
		OptionalDependencies: make(map[string]string),
	}
	for _, platform := range []struct{ arch, cpu string }{{"amd64", "x64"}, {"arm64", "arm64"}} {
		name := launcher.Name + "-linux-" + platform.cpu
		launcher.CPU = append(launcher.CPU, platform.cpu)
		launcher.OptionalDependencies[name] = version
		meta := npmManifest{Name: name, CPU: []string{platform.cpu}}
		if err := write(meta, member{"sukashi", binaries[platform.arch], 0755}); err != nil {
			return err
		}
	}
	return write(launcher, member{"launcher.cjs", nil, 0755})
}

func writeTGZ(dest, path string, files []member) error {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, file := range files {
		h := tar.Header{
			Name: "package/" + file.name, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR,
			Size: int64(len(file.body)), Mode: int64(file.mode),
		}
		if err := tw.WriteHeader(&h); err != nil {
			return err
		}
		if _, err := tw.Write(file.body); err != nil {
			return err
		}
	}
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dest, path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	raw := buf.Bytes()
	_, err = f.Write(raw)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	fmt.Printf("%x  %s\n", sha256.Sum256(raw), path)
	return nil
}
