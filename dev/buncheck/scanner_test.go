//go:build linux && amd64 && sukashi_bun

package buncheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/hokupod/sukashi/dev/fixtures"
	"github.com/hokupod/sukashi/packagewire"
)

const manifest = `{"name":"local-test-root","version":"1.0.0","private":true,"dependencies":{"sukashi-sample":"file:./artifact.tgz"}}`

// Only the generated, single-dependency fixture lock is an authority here.
func (h host) preflight(t *testing.T, lock []byte, archive string, want int) []byte {
	t.Helper()
	dir := workspace(t)
	policy := stage(t, dir, "package-lock.json", lock)
	got := run(t, dir, h.cli, "package", "npm", "--", policy, archive)
	result, err := packagewire.Check(got.out, got.code)
	if err != nil || len(got.diag) != 0 || got.code != want {
		t.Fatal("unexpected preflight result")
	}
	if got.code != 0 {
		return nil
	}
	if result.Mode != "npm" || len(result.Items) != 1 || !result.Items[0].Bound {
		t.Fatal("missing binding")
	}
	var fixture struct {
		Packages map[string]struct{ Version, Resolved, Integrity string }
	}
	if json.Unmarshal(lock, &fixture) != nil {
		t.Fatal("invalid fixture")
	}
	const name = "sukashi-sample"
	rec := fixture.Packages["node_modules/"+name]
	b, err := json.Marshal(map[string]string{
		"name": name, "version": rec.Version, "tarball": rec.Resolved, "integrity": rec.Integrity,
	})
	if err != nil {
		t.Fatal("cannot encode approval")
	}
	return b
}

func TestPreflightStops(t *testing.T) {
	h := trustedHost(t)
	context := fixtures.NPM("普通\u3000の文書")
	dir := workspace(t)
	if h.preflight(t, fixtures.NPMLock(context), stage(t, dir, "context.tgz", context), 1) != nil ||
		h.preflight(t, fixtures.NPMLock(fixtures.NPM("text")), stage(t, dir, "other.tgz", fixtures.NPM("other")), 2) != nil {
		t.Fatal("preflight produced an approval")
	}
}

func TestSecurityScanner(t *testing.T) {
	h := trustedHost(t)
	const text = "普通の文書"
	original, other := fixtures.NPM(text), fixtures.NPM("other")
	lock, otherLock := fixtures.NPMLock(original), fixtures.NPMLock(other)
	approved := h.preflight(t, lock, stage(t, workspace(t), "reference.tgz", original), 0)

	for _, tc := range []struct {
		name, module, marker string
		staged, lock, record []byte
		code                 int
	}{
		{"default", "scanner", "", original, lock, nil, 1},
		{"approved", "fixture", "fixture-accepted", original, lock, approved, 0},
		{"different", "fixture", "fixture-stopped", other, otherLock, approved, 1},
		{"missing", "fixture", "fixture-stopped", original, lock, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := workspace(t)
			stage(t, dir, "scanner.mjs", read(t, "../../adapters/bun/scanner.mjs"))
			stage(t, dir, "fixture.mjs", read(t, "fixture.mjs"))
			stage(t, dir, "package.json", []byte(manifest))
			stage(t, dir, "bunfig.toml", []byte("[install.security]\nscanner = \"./"+tc.module+".mjs\"\n"))
			archive := stage(t, dir, "artifact.tgz", tc.staged)
			// Even the negative callback tests use independently cleared fixtures.
			selected := h.preflight(t, tc.lock, archive, 0)
			if bytes.Equal(selected, tc.record) != (tc.code == 0) {
				t.Fatal("unexpected fixture pairing")
			}
			if tc.record != nil {
				stage(t, dir, "approved.json", tc.record)
			}
			got := h.install(t, dir)
			if got.code != tc.code || !bytes.Equal(tc.staged, read(t, archive)) {
				t.Fatal("unexpected installer result or input changed")
			}
			var markers int
			for _, line := range bytes.Split(got.diag, []byte{'\n'}) {
				if bytes.HasPrefix(line, []byte("fixture-")) {
					if string(line) != tc.marker {
						t.Fatal("unexpected scanner decision")
					}
					markers++
				}
			}
			if tc.marker != "" && markers != 1 {
				t.Fatal("expected one actual scanner call")
			}
			module := filepath.Join(dir, "node_modules", "sukashi-sample")
			if got.code == 0 {
				if string(read(t, filepath.Join(module, "notes.txt"))) != text ||
					string(read(t, filepath.Join(module, "package.json"))) != fixtures.Manifest {
					t.Fatal("installed content differs")
				}
				return
			}
			if _, err := os.Lstat(module); !errors.Is(err, os.ErrNotExist) ||
				!bytes.Contains(got.out, []byte("FATAL: sukashi-policy")) ||
				!bytes.Contains(got.out, []byte("Package verification incomplete.")) {
				t.Fatal("expected a fixed fatal and no installed module")
			}
			cached, err := filepath.Glob(filepath.Join(dir, "cache", "*", "notes.txt"))
			if err != nil || len(cached) != 1 {
				t.Fatal("pinned Bun cache behavior changed, review isolation")
			}
			t.Log("fatal prevented placement but left an extracted fixture in the disposable cache")
		})
	}
}
