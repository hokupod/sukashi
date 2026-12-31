//go:build linux && amd64 && sukashi_bun

package buncheck

import (
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hokupod/sukashi/dev/fixtures"
	"github.com/hokupod/sukashi/packagewire"
)

type localDependency struct {
	name, version, filename string
	manifest, notes         string
	integrity               string
	archive                 []byte
}

func dependency(slot int, name, version, notes string) localDependency {
	manifest := fmt.Sprintf(`{"name":"%s","version":"%s"}`, name, version)
	archive := fixtures.TGZ(
		fixtures.File{Name: "package/package.json", Text: manifest},
		fixtures.File{Name: "package/notes.txt", Text: notes},
	)
	digest := sha512.Sum512(archive)
	return localDependency{
		name: name, version: version, filename: fmt.Sprintf("artifact-%d-%s.tgz", slot, version),
		manifest: manifest, notes: notes, archive: archive,
		integrity: "sha512-" + base64.StdEncoding.EncodeToString(digest[:]),
	}
}

type pair [2]localDependency

func encoded(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal("fixture encoding failed")
	}
	return raw
}

func (p pair) project(t *testing.T) []byte {
	deps := make(map[string]string)
	for _, d := range p {
		deps[d.name] = "file:./" + d.filename
	}
	return encoded(t, map[string]any{"name": "sukashi-local-runner", "version": "1.0.0", "private": true, "dependencies": deps})
}

// The approved reference and expected files come from the two source texts,
// independently of the installer, its cache and its notification.
func (p pair) preflight(t *testing.T, h host, dir string) []byte {
	t.Helper()
	requires := make(map[string]string)
	records := map[string]any{"": map[string]any{"dependencies": requires}}
	var approved []map[string]string
	var files []string
	for _, d := range p {
		path := filepath.Join(dir, d.filename)
		if _, err := os.Lstat(path); os.IsNotExist(err) {
			stage(t, dir, d.filename, d.archive)
		}
		requireBytes(t, path, d.archive)
		files = append(files, path)
		url := "https://registry.npmjs.org/" + d.name + "/-/" + d.name + "-" + d.version + ".tgz"
		requires[d.name] = d.version
		records["node_modules/"+d.name] = map[string]string{"version": d.version, "resolved": url, "integrity": d.integrity}
		approved = append(approved, map[string]string{"name": d.name, "version": d.version, "tarball": url, "integrity": d.integrity})
	}
	lock := encoded(t, map[string]any{"lockfileVersion": 3, "packages": records})
	policy := stage(t, t.TempDir(), "package-lock.json", lock)
	got := run(t, dir, h.cli, "package", "npm", "--", policy, files[0], files[1])
	result, err := packagewire.Check(got.out, got.code)
	if err != nil || got.code != 0 || len(got.diag) != 0 || result.Mode != "npm" || len(result.Items) != len(p) {
		t.Fatal("preflight failed, do not install")
	}
	for _, item := range result.Items {
		if !item.Bound || item.Reused {
			t.Fatal("missing distinct bindings")
		}
	}
	return encoded(t, approved)
}

func entries(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	stat, err := os.Lstat(dir)
	if err != nil || !stat.IsDir() {
		t.Fatal("expected a local directory")
	}
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal("directory unreadable")
	}
	return list
}

func requireBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	stat, err := os.Lstat(path)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() != int64(len(want)) || !bytes.Equal(read(t, path), want) {
		t.Fatal("file unverified, stop and use a fresh workspace and cache")
	}
}

func (d localDependency) checkCopy(t *testing.T, dir string) {
	t.Helper()
	if len(entries(t, dir)) != 3 {
		t.Fatal("unexpected package files")
	}
	requireBytes(t, filepath.Join(dir, "package.json"), []byte(d.manifest))
	requireBytes(t, filepath.Join(dir, "notes.txt"), []byte(d.notes))
	requireBytes(t, filepath.Join(dir, ".bun-tag"), []byte(d.integrity))
}

func (p pair) checkPlacement(t *testing.T, dir string) {
	t.Helper()
	requireBytes(t, filepath.Join(dir, "package.json"), p.project(t))
	modules := filepath.Join(dir, "node_modules")
	if len(entries(t, modules)) != len(p) {
		t.Fatal("unexpected installed set")
	}
	for _, d := range p {
		requireBytes(t, filepath.Join(dir, d.filename), d.archive)
		d.checkCopy(t, filepath.Join(modules, d.name))
	}
}

// Observe only the disposable cache. Never follow its package index links
// or use a cache entry as authorization for an install.
type cacheCopies map[string]localDependency

func (want cacheCopies) check(t *testing.T, dir string) {
	t.Helper()
	names := map[string]bool{}
	for _, d := range want {
		names[d.name] = true
	}
	list := entries(t, dir)
	if len(list) != len(want)+len(names) {
		t.Fatal("unexpected dedicated cache state")
	}
	seen := map[string]bool{}
	for _, entry := range list {
		if !entry.IsDir() {
			t.Fatal("unexpected cache entry type")
		}
		if names[entry.Name()] {
			continue
		}
		folder := filepath.Join(dir, entry.Name())
		tag := filepath.Join(folder, ".bun-tag")
		if stat, err := os.Lstat(tag); err != nil || !stat.Mode().IsRegular() || stat.Size() != 95 {
			t.Fatal("expected a local SHA-512 tag")
		}
		key := string(read(t, tag))
		d, ok := want[key]
		if !ok || seen[key] {
			t.Fatal("unexpected cached copy")
		}
		seen[key] = true
		d.checkCopy(t, folder)
	}
	if len(seen) != len(want) {
		t.Fatal("missing cached copy")
	}
}

func stageJSON(t *testing.T, dir, name string, b []byte) {
	t.Helper()
	if os.Rename(stage(t, dir, "next.json", b), filepath.Join(dir, name)) != nil {
		t.Fatal("cannot stage trusted input")
	}
}

func newProject(t *testing.T, p pair, profile string) string {
	t.Helper()
	dir := workspace(t)
	stage(t, dir, "scanner.mjs", read(t, "../../adapters/bun/scanner.mjs"))
	stage(t, dir, "fixture.mjs", read(t, "fixture.mjs"))
	stage(t, dir, "bunfig.toml", []byte("[install.security]\nscanner = \"./fixture.mjs\"\n"))
	if profile == "named-add" {
		// Bun add opens the synthetic root manifest for editing.
		if os.WriteFile(filepath.Join(dir, "package.json"), p.project(t), 0600) != nil {
			t.Fatal("cannot create test project")
		}
	} else {
		stage(t, dir, "package.json", p.project(t))
	}
	return dir
}

func projectLock(t *testing.T, dir string, save bool) []byte {
	t.Helper()
	path := filepath.Join(dir, "bun.lock")
	stat, err := os.Lstat(path)
	if !save && os.IsNotExist(err) {
		return nil
	}
	if !save || err != nil || !stat.Mode().IsRegular() || stat.Size() == 0 || stat.Size() > 1<<20 {
		t.Fatal("unexpected Bun lock state")
	}
	return read(t, path)
}

func (h host) exercise(t *testing.T, profile string, first, next pair) {
	var dir, cache string
	var copies cacheCopies
	var lock []byte
	for _, trial := range []struct {
		step string
		want pair
	}{
		{"initial", first}, {"repeat", first}, {"update", next}, {"repeat-update", next},
	} {
		current := trial.want
		fresh := dir == "" || profile == "fresh" || profile == "frozen"
		repeat := trial.step == "repeat" || trial.step == "repeat-update"
		replay := profile == "frozen" && repeat
		named := profile == "named-add" && trial.step == "update"
		if fresh {
			cache = t.TempDir()
			copies = cacheCopies{}
		}
		if fresh || profile == "cache-only" {
			dir = newProject(t, current, profile)
		} else if trial.step == "update" && !named {
			stageJSON(t, dir, "package.json", current.project(t))
		}
		copies.check(t, cache)
		before := len(copies)
		stageJSON(t, dir, "approved.json", current.preflight(t, h, dir))
		args := []string{"install", "--offline", "--ignore-scripts", "--no-env-file", "--backend", "copyfile"}
		switch {
		case named:
			args[0] = "add"
			args = append(args, "file:./"+current[1].filename)
		case replay:
			stage(t, dir, "bun.lock", lock)
			args = append(args, "--frozen-lockfile")
		case profile == "no-save":
			args = append(args, "--no-save")
		}
		got := runWithCache(t, dir, cache, h.bun, args...)
		if bytes.Count(got.diag, []byte("fixture-")) != 1 {
			t.Fatal("missing or repeated scanner result")
		}
		for _, d := range current {
			copies[d.integrity] = d
		}
		copies.check(t, cache)
		if named {
			if got.code != 1 || !bytes.Contains(got.diag, []byte("fixture-partial\n")) ||
				!bytes.Contains(got.out, []byte("FATAL: sukashi-policy")) ||
				!bytes.Contains(got.out, []byte("Incomplete local pair.")) {
				t.Fatal("expected refusal of a partial notification")
			}
			first.checkPlacement(t, dir)
			requireBytes(t, filepath.Join(dir, current[1].filename), current[1].archive)
			if !bytes.Equal(lock, projectLock(t, dir, true)) {
				t.Fatal("prior lock differs after refusal")
			}
			t.Logf("stopped on partial notification, previous pair, manifest and lock intact, cached=%d->%d", before, len(copies))
			return
		}
		if got.code != 0 || !bytes.Contains(got.diag, []byte("fixture-accepted\n")) {
			t.Fatal("full notification required")
		}
		current.checkPlacement(t, dir)
		after := projectLock(t, dir, profile != "no-save")
		if lock != nil && bytes.Equal(after, lock) != repeat {
			t.Fatal("expected identical locks only for identical versions")
		}
		lock = after
		t.Logf("step=%s empty_cache=%t frozen=%t checked=2 placed=2 cached=%d->%d", trial.step, before == 0, replay, before, len(copies))
	}
}

func TestLocalPairUpdates(t *testing.T) {
	h := trustedHost(t)
	first := pair{dependency(1, "sukashi-paper", "1.0.0", "紙"), dependency(2, "sukashi-ink", "1.0.0", "墨")}
	next := pair{first[0], dependency(2, "sukashi-ink", "1.1.0", "新しい墨")}
	for _, profile := range []string{"fresh", "frozen", "cache-only", "saved-lock", "no-save", "named-add"} {
		t.Run(profile, func(t *testing.T) { h.exercise(t, profile, first, next) })
	}
}
