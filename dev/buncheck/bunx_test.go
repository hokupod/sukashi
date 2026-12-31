//go:build linux && amd64 && sukashi_bun

package buncheck

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/hokupod/sukashi/dev/fixtures"
	"github.com/hokupod/sukashi/packagewire"
	"github.com/hokupod/sukashi/report"
)

const localRunner = `{
    "name": "sukashi-local-runner", "private": true, "version": "1.0.0",
    "dependencies": {
        "@hokupod/sukashi": "file:./hokupod-sukashi-0.2.0.tgz",
        "@hokupod/sukashi-linux-x64": "file:./hokupod-sukashi-linux-x64-0.2.0.tgz"
    }
}`

func (h host) runner(t *testing.T) string {
	t.Helper()
	dir := workspace(t)
	for _, file := range []struct{ name, digest string }{
		{"hokupod-sukashi-0.2.0.tgz", "db8567843ff3386c7abf7558e2ec9b6e9d681a4f8928085b00d9f096e0545995"},
		{"hokupod-sukashi-linux-x64-0.2.0.tgz", "0ad77d15d1cab0ed5ed14105cdfce01da35aca239e336924eec478a9c5a6e8bd"},
	} {
		src := filepath.Join(h.artifacts, "npm", file.name)
		fixedFile(t, src, file.digest)
		fixedFile(t, stage(t, dir, file.name, read(t, src)), file.digest)
	}
	stage(t, dir, "package.json", []byte(localRunner))
	if h.install(t, dir).code != 0 {
		t.Fatal("offline launcher setup failed")
	}
	modules := filepath.Join(dir, "node_modules")
	scope := filepath.Join(modules, "@hokupod")
	script := filepath.Join(scope, "sukashi", "launcher.cjs")
	bin, err := filepath.EvalSymlinks(filepath.Join(modules, ".bin", "sukashi"))
	if err != nil || bin != script {
		t.Fatal("unexpected launcher selection")
	}
	fixedFile(t, script, "c4e93d3983b1c513c433e33342a3bcc28537d5d676d8d06cc9cf96cae561e0fd")
	fixedFile(t, filepath.Join(scope, "sukashi-linux-x64", "sukashi"), cliHash)
	return dir
}

func TestBunx(t *testing.T) {
	h := trustedHost(t)
	bunx := filepath.Join(filepath.Dir(h.bun), "bunx")
	bunInfo, err := os.Stat(h.bun)
	xInfo, xErr := os.Stat(bunx)
	if err != nil || xErr != nil || !os.SameFile(bunInfo, xInfo) {
		t.Fatal("bunx must name the same pinned executable")
	}
	runner := h.runner(t)
	dir := t.TempDir()
	input := stage(t, dir, "note.txt", []byte("日本語"))
	data := fixtures.NPM("text")
	lock := stage(t, dir, "package-lock.json", fixtures.NPMLock(data))
	sample := stage(t, dir, "sample.tgz", data)
	review := stage(t, dir, "review.tgz", fixtures.NPM("普通\u3000の文書"))
	prefix := []string{"--bun", "--no-install", "--ignore-scripts", "--package", "@hokupod/sukashi", "sukashi", "--"}
	for _, tc := range []struct {
		name string
		code int
		args []string
	}{
		{"file", 0, []string{"--", input}},
		{"human", 0, []string{"--human", "--", input}},
		{"bound", 0, []string{"package", "npm", "--", lock, sample}},
		{"context", 1, []string{"package", "--", review}},
		{"incomplete", 2, []string{"package", "npm", "--", lock, review}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			direct := run(t, runner, h.cli, tc.args...)
			got := run(t, runner, bunx, append(prefix, tc.args...)...)
			if direct.code != tc.code || got.code != tc.code || len(direct.diag)+len(got.diag) != 0 ||
				len(got.out) == 0 || !bytes.Equal(got.out, direct.out) {
				t.Fatal("launcher result differs")
			}
			switch tc.args[0] {
			case "package":
				if _, err := packagewire.Check(got.out, got.code); err != nil {
					t.Fatal("invalid package response")
				}
			case "--":
				if _, err := report.Check(got.out, got.code); err != nil {
					t.Fatal("invalid file response")
				}
			}
		})
	}
}
