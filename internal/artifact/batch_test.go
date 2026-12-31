//go:build linux && (amd64 || arm64) && !android

package artifact

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hokupod/sukashi/dev/fixtures"
	"github.com/hokupod/sukashi/internal/container"
	"github.com/hokupod/sukashi/internal/pins"
	"github.com/hokupod/sukashi/packagewire"
	"github.com/hokupod/sukashi/report"
)

func file(name, text string) fixtures.File { return fixtures.File{Name: name, Text: text} }

func write(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func runCase(t *testing.T, want int, args ...string) packagewire.Result {
	t.Helper()
	raw, code := packagewire.Encode(Run(args))
	r, err := packagewire.Check(raw, code)
	if err != nil || code != want || r.Error == "internal" || len(raw) > report.MaxJSON ||
		bytes.Contains(raw, []byte("Visible")) || bytes.Contains(raw, []byte("sukashi-sample")) || bytes.Contains(raw, []byte("sha512-")) {
		t.Fatalf("expected %d got code=%d error=%q length=%d", want, code, r.Error, len(raw))
	}
	return r
}

func TestInputs(t *testing.T) {
	d := t.TempDir()
	clean := fixtures.ZIP(file("Visible instructions.txt", "日本語"))
	p := write(t, d, "Visible instructions.zip", clean)
	if got := runCase(t, 0, "--", p, p); got.Items[1].Reused || got.Items[0].Bound {
		t.Fatal("unbound reuse")
	}
	for _, args := range [][]string{nil, {"--"}, {"--", "."}, {"npm", "--", p, p}, {"uv", "--", p}, {"--", d}, {"--", d + "/no.zip"}, {"--", write(t, d, "file.none", clean)}, {"--", write(t, d, "empty.zip", nil)}} {
		runCase(t, 2, args...)
	}
	if err := os.Symlink(p, d+"/link.zip"); err != nil {
		t.Fatal(err)
	}
	runCase(t, 2, "--", d+"/link.zip")
	args := []string{"--"}
	for range packagewire.MaxItems {
		args = append(args, p)
	}
	runCase(t, 0, args...)
	if runCase(t, 2, append(args, p)...).Error != "limit" {
		t.Fatal("batch limit")
	}
	for _, name := range []string{"big.zip", "big.lock"} {
		path := write(t, d, name, nil)
		size := int64(container.MaxPacked + 1)
		if name == "big.lock" {
			size = pins.MaxLock + 1
		}
		if err := os.Truncate(path, size); err != nil {
			t.Fatal(err)
		}
		args := []string{"--", path}
		if name == "big.lock" {
			args = []string{"npm", "--", path, p}
		}
		if runCase(t, 2, args...).Error != "limit" {
			t.Fatal("file limit")
		}
	}
}

func TestTextAndCoverage(t *testing.T) {
	for _, tc := range []struct {
		f                      fixtures.File
		code                   int
		problem                string
		context, skipped, hook int
	}{
		{file("日本語/例.md", "テスト"), 0, "none", 0, 0, 0},
		{file("Visible instructions.txt", "\u845b\U000e0100"), 1, "none", 1, 0, 0},
		{file("Visible.txt", "\u2764\ufe0f"), 1, "none", 1, 0, 0},
		{file("a.txt", "\u2066"), 1, "none", 0, 0, 0},
		{file("a.txt", "\ue001"), 1, "none", 0, 0, 0},
		{file("a.txt", "\xff"), 2, "none", 0, 1, 0},
		{file("a.txt", "\x00"), 2, "none", 0, 1, 0},
		{file("a.zip", "note"), 2, "none", 0, 1, 0},
		{file("a.bin", "note"), 2, "none", 0, 1, 0},
		{file("a.pth", ""), 1, "none", 0, 0, 1},
		{file("a.start", ""), 1, "none", 0, 0, 1},
		{file("package.json", `{"scripts":{"postinstall":""}}`), 1, "none", 0, 0, 1},
		{file("package.json", "{"), 2, "metadata", 0, 0, 0},
		{file("empty/", ""), 2, "none", 0, 0, 0},
		{file("a/./note.txt", ""), 2, "path", 0, 0, 0},
	} {
		p := write(t, t.TempDir(), "example.zip", fixtures.ZIP(tc.f))
		got := runCase(t, tc.code, "--", p).Items[0]
		if got.Problem != tc.problem || got.Uninspected != tc.skipped || got.Startup != tc.hook || got.Unicode != nil && got.Unicode.Context != tc.context {
			t.Fatal("text coverage")
		}
	}
}

func TestCompleteArchive(t *testing.T) {
	d := t.TempDir()
	zip := fixtures.ZIP(file("a.txt", "note"))
	tar := fixtures.NPM("note")
	for _, tc := range []struct {
		name    string
		data    []byte
		problem string
	}{
		{"cut.zip", zip[:len(zip)-1], "malformed"},
		{"cut.tgz", tar[:len(tar)-1], "malformed"},
		{"duplicate.zip", fixtures.ZIP(file("A.txt", "note"), file("a.txt", "note")), "duplicate"},
		{"duplicate.tgz", fixtures.TGZ(file("a", ""), file("a/b", "")), "duplicate"},
		{"empty.tgz", fixtures.TGZ(), "malformed"},
		{"file.zip", fixtures.ZIP(file("note.txt", strings.Repeat("a", container.MaxFile+1))), "limit"},
		{"wrong.whl", zip, "metadata"},
	} {
		p := write(t, d, tc.name, tc.data)
		i := runCase(t, 2, "--", p).Items[0]
		if i.Problem != tc.problem || i.Unicode != nil {
			t.Fatalf("expected %s got %s", tc.problem, i.Problem)
		}
	}
}

func TestWheelRecords(t *testing.T) {
	d := t.TempDir()
	w := fixtures.Wheel("note")
	p := write(t, d, fixtures.WheelName, w)
	runCase(t, 0, "--", p)
	for _, modify := range []func([]fixtures.File) []fixtures.File{
		func(f []fixtures.File) []fixtures.File { f[0].Text = "other"; return f },
		func(f []fixtures.File) []fixtures.File { return f[1:] },
		func(f []fixtures.File) []fixtures.File { return f[:3] },
		func(f []fixtures.File) []fixtures.File { f[3].Text += fixtures.Info + "RECORD,,\n"; return f },
		func(f []fixtures.File) []fixtures.File { f[1].Text = ""; return f },
		func(f []fixtures.File) []fixtures.File { return append(f, file("extra.txt", "note")) },
	} {
		files := modify(fixtures.WheelFiles(file("a.txt", "note")))
		write(t, d, fixtures.WheelName, fixtures.ZIP(files...))
		if runCase(t, 2, "--", p).Items[0].Problem != "metadata" {
			t.Fatal("wheel record validation")
		}
	}
}

func TestPins(t *testing.T) {
	d := t.TempDir()
	for _, tc := range []struct {
		mode, lock, name string
		build            func(string) []byte
		pin              func([]byte) []byte
	}{
		{"npm", "package-lock.json", "notes.tgz", fixtures.NPM, fixtures.NPMLock},
		{"uv", "uv.lock", fixtures.WheelName, fixtures.Wheel, fixtures.UVLock},
	} {
		raw := tc.build("note")
		p := write(t, d, tc.name, raw)
		lock := write(t, d, tc.lock, tc.pin(raw))
		good := runCase(t, 0, tc.mode, "--", lock, p, p)
		if !good.Items[0].Bound || good.Items[0].Reused || !good.Items[1].Bound || !good.Items[1].Reused {
			t.Fatal("cache reuse")
		}
		if tc.mode == "uv" {
			q := write(t, d, "other-1.0.0-py3-none-any.whl", raw)
			if runCase(t, 2, tc.mode, "--", lock, p, q).Items[1].Problem != "binding" {
				t.Fatal("filename bypassed")
			}
		}
		other := tc.build("other")
		write(t, d, tc.name, other)
		if runCase(t, 2, tc.mode, "--", lock, p).Items[0].Problem != "binding" {
			t.Fatal("digest mismatch")
		}
		flagged := tc.build("\u2066")
		write(t, d, tc.name, flagged)
		write(t, d, tc.lock, tc.pin(flagged))
		if got := runCase(t, 1, tc.mode, "--", lock, p, p); !got.Items[0].Bound || got.Items[1].Reused {
			t.Fatal("findings reuse")
		}
	}
}

func TestVersionedCache(t *testing.T) {
	raw := fixtures.NPM("note")
	p, ok := pins.ParseNPM(fixtures.NPMLock(raw))
	if !ok {
		t.Fatal("fixture")
	}
	b := batch{npm: p, mode: "npm", cache: make(map[key]cached)}
	for _, v := range []versions{{"a", "b", "c", "d"}, {"x", "b", "c", "d"}, {"a", "x", "c", "d"}, {"a", "b", "x", "d"}, {"a", "b", "c", "x"}} {
		b.versions = v
		if a := b.check("note.tgz", raw); !a.Bound || a.Reused {
			t.Fatal("stale match")
		}
		if !b.check("note.tgz", raw).Reused {
			t.Fatal("no reuse")
		}
	}
	b.budget.Members = container.MaxMembers
	if i := b.check("note.tgz", raw); i.Problem != "limit" {
		t.Fatal("cache did not charge quota")
	}
}

func TestVersionPins(t *testing.T) {
	v, err := os.ReadFile("../../VERSION")
	if err != nil || string(v) != current.scanner+"\n" {
		t.Fatal("scanner version drift")
	}
	raw, err := os.ReadFile("../../cmd/ucdgen/SHA256SUMS")
	if err != nil || !bytes.Contains(raw, []byte("./"+current.unicode+"/")) || !bytes.Contains(raw, []byte("IVD_Sequences-"+current.ivd+".txt")) {
		t.Fatal("Unicode version drift")
	}
}
