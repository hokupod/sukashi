//go:build linux && (amd64 || arm64) && !android

package scan

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/hokupod/sukashi/report"
)

func TestReadRegular(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "note")
	if err := os.WriteFile(f, []byte("abc"), 0600); err != nil {
		t.Fatal(err)
	}
	if b, why := ReadRegular(f, 3); why != "" || string(b) != "abc" {
		t.Fatal("exact limit")
	}
	reject := func(p string, limit int, want string) {
		t.Helper()
		if b, why := ReadRegular(p, limit); b != nil || why != want {
			t.Fatalf("expected %s, got %s", want, why)
		}
	}
	reject(f, 2, "limit")
	reject(f, -1, "input")
	reject(f, report.MaxTotal+1, "input")
	for _, p := range []string{"", "/", "note", d, d + "/./note", d + "/missing", f + "\x00"} {
		reject(p, 3, "input")
	}
	if err := os.Symlink(f, d+"/link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(d, d+"/via"); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(d+"/pipe", 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(f, d+"/alias"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{d + "/link", d + "/via/note", d + "/pipe", d + "/alias", f} {
		reject(p, 3, "input")
	}
}

func TestReadRegularBindingChange(t *testing.T) {
	d := t.TempDir()
	name := filepath.Join(d, "note")
	if err := os.WriteFile(name, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if b, why := ReadRegular(name, 0); len(b) != 0 || why != "" {
		t.Fatal("empty input")
	}
	fd, err := pin(cwd, name)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(name, d+"/other"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if match, closed := stillBound(cwd, name, fd, &st); match || !closed {
		t.Fatal("binding change not detected")
	}
}
