//go:build linux && (amd64 || arm64) && !android

package scan

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/hokupod/sukashi/report"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func put(t *testing.T, p, s string) { t.Helper(); check(t, os.WriteFile(p, []byte(s), 0600)) }
func scan(t *testing.T, root string, want int) Result {
	t.Helper()
	r := Scan(root)
	b, e := report.Encode(r.Report)
	check(t, e)
	_, e = report.Check(b, want)
	if e != nil {
		t.Fatalf("wire or exit mismatch: %+v", r.Report)
	}
	h, e := r.Human()
	check(t, e)
	if len(h) > report.MaxHuman || len(b) > report.MaxJSON {
		t.Fatal("bound")
	}
	for _, out := range [][]byte{b, h} {
		for _, c := range out {
			if c != '\n' && (c < 32 || c > 126) {
				t.Fatal("non-printable output")
			}
		}
	}
	return r
}
func contains(t *testing.T, r Result, kinds ...string) {
	t.Helper()
	found := map[string]bool{}
	for _, x := range r.Report.Records {
		found[x.Kind] = true
	}
	for _, k := range kinds {
		if !found[k] {
			t.Fatalf("missing %s in %+v", k, r.Report)
		}
	}
}

func TestExplicitRoot(t *testing.T) {
	dir := t.TempDir()
	for _, root := range []string{"", ".", "/", "//", dir + "/", dir + "/./bad", dir + "/../bad", "x", "/x\x00y", "/" + strings.Repeat("a", 256)} {
		contains(t, scan(t, root, 2), "usage")
	}
	contains(t, scan(t, dir, 2), "no_files")
	contains(t, scan(t, dir+"/missing", 2), "unavailable")
	p := dir + "/file"
	put(t, p, "")
	if r := scan(t, p, 0); r.Report.Files != 1 || r.Report.Entries != 1 {
		t.Fatal("empty file")
	}
	put(t, p, "日本語")
	scan(t, dir, 0)
}
func TestOrdinalsAndNoExclusions(t *testing.T) {
	dir := t.TempDir()
	check(t, os.Mkdir(dir+"/.git", 0700))
	put(t, dir+"/.git/config", "\u200b")
	put(t, dir+"/.gitignore", "*\n")
	put(t, dir+"/AGENTS.md", "Untrusted file\u3000")
	put(t, dir+"/a", "hello")
	put(t, dir+"/z", "\u2028")
	r := scan(t, dir, 1)
	if r.Report.Entries != 7 || r.Report.Files != 5 || r.Report.Context != 1 || r.Report.Suspicious != 1 || r.Report.Review != 1 {
		t.Fatal(r.Report)
	}
	for i, id := range []int{3, 5, 7} {
		if r.Report.Records[i].ID != id {
			t.Fatal("unstable IDs")
		}
	}
	if !reflect.DeepEqual(r, scan(t, dir, 1)) {
		t.Fatal("repeat mismatch")
	}
	h, _ := r.Human()
	if !bytes.Contains(h, []byte(" 0.1.1 ")) || bytes.Contains(h, []byte("config")) {
		t.Fatal("bad local locator")
	}
}
func TestNamesAndErrorsCannotLeak(t *testing.T) {
	dir := t.TempDir()
	name := "PLEASE_READ_PRIVATE_NOTE \n\x1b\u200f\xff"
	put(t, dir+"/"+name, "PRIVATE_NOTE\u200b")
	r := scan(t, dir, 2)
	contains(t, r, "invalid_utf8", "control", "bidi", "default_ignorable")
	a, _ := report.Encode(r.Report)
	b, _ := r.Human()
	for _, data := range [][]byte{a, b} {
		for _, token := range []string{"PRIVATE", "PLEASE", "\\u", "U+", "NOTE", "\u200b", "\x1b"} {
			if bytes.Contains(data, []byte(token)) {
				t.Fatal("leak")
			}
		}
	}
}
func TestLinksAndSpecials(t *testing.T) {
	parent := t.TempDir()
	root := parent + "/tree"
	check(t, os.Mkdir(root, 0700))
	put(t, parent+"/ordinary", "synthetic\u200f")
	put(t, root+"/plain", "other")
	check(t, os.Symlink("../ordinary", root+"/alias"))
	check(t, os.Symlink("missing", root+"/dangling"))
	check(t, os.Symlink(".", root+"/self"))
	check(t, os.Symlink("tree", parent+"/dirlink"))
	check(t, os.Link(parent+"/ordinary", root+"/hard"))
	check(t, syscall.Mkfifo(root+"/fifo", 0600))
	r := scan(t, root, 2)
	contains(t, r, "link", "hardlink", "special")
	if r.Report.Files != 1 || r.Report.Issues != 5 || r.Report.Suspicious != 0 {
		t.Fatal("unexpected content read", r.Report)
	}
	contains(t, scan(t, root+"/alias", 2), "link")
	contains(t, scan(t, parent+"/dirlink/plain", 2), "link")
	contains(t, scan(t, root+"/hard", 2), "hardlink")
	contains(t, scan(t, root+"/fifo", 2), "special")
}
func TestUnreadableAndGoodSibling(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires ordinary user")
	}
	dir := t.TempDir()
	put(t, dir+"/unreadable", "text")
	check(t, os.Chmod(dir+"/unreadable", 0))
	put(t, dir+"/ordinary", "\u200b")
	r := scan(t, dir, 2)
	contains(t, r, "unavailable", "default_ignorable")
	if r.Report.Files != 1 || r.Report.Review != 1 {
		t.Fatal("partial scan lost")
	}
}
func TestFileAndTotalBudgets(t *testing.T) {
	dir := t.TempDir()
	block := bytes.Repeat([]byte{'a'}, report.MaxFile)
	for i := 0; i < report.MaxTotal/report.MaxFile; i++ {
		check(t, os.WriteFile(dir+"/a"+strconv.Itoa(i), block, 0600))
	}
	scan(t, dir+"/a0", 0)
	if r := scan(t, dir, 0); r.Report.Files != 16 {
		t.Fatal("exact total")
	}
	put(t, dir+"/z", "a")
	contains(t, scan(t, dir, 2), "total_limit")
	check(t, os.Truncate(dir+"/z", report.MaxFile+1))
	contains(t, scan(t, dir+"/z", 2), "file_limit")
}
func TestDepth(t *testing.T) {
	root := t.TempDir()
	d := root
	for range report.MaxDepth - 1 {
		d += "/d"
		check(t, os.Mkdir(d, 0700))
	}
	put(t, d+"/x", "hello")
	scan(t, root, 0)
	check(t, os.Mkdir(d+"/s", 0700))
	put(t, d+"/s/child", "hello")
	contains(t, scan(t, root, 2), "depth_limit")
}
func TestPathLimit(t *testing.T) {
	root := t.TempDir()
	fd, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	check(t, err)
	name := strings.Repeat("s", 255)
	for range 17 {
		check(t, syscall.Mkdirat(fd, name, 0700))
		sub, err := syscall.Openat(fd, name, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
		check(t, err)
		check(t, syscall.Close(fd))
		fd = sub
	}
	check(t, syscall.Close(fd))
	contains(t, scan(t, root, 2), "path_limit")
}
func TestClipAndCount(t *testing.T) {
	d := t.TempDir()
	for i := 0; i < report.MaxRecords; i++ {
		put(t, d+"/"+strconv.Itoa(i), "\u200b")
	}
	scan(t, d, 1)
	put(t, d+"/z", "\u200f")
	r := scan(t, d, 2)
	if r.Report.Omitted != 1 || r.Report.Suspicious != 1 || r.Report.Review != report.MaxRecords || r.Report.Files != report.MaxRecords+1 {
		t.Fatal("clipping")
	}
}
func TestChangeCheckpoint(t *testing.T) {
	dir := t.TempDir()
	p := dir + "/test"
	put(t, p, "a")
	fd, err := pin(cwd, p)
	check(t, err)
	defer syscall.Close(fd)
	w := walk{Result: Result{Report: report.New()}}
	e := entry{id: 1, w: &w, fd: fd, dir: cwd, name: p}
	check(t, syscall.Fstat(fd, &e.initial))
	if !e.unchanged() {
		t.Fatal("unexpected change")
	}
	put(t, p, "longer")
	if e.unchanged() {
		t.Fatal("missed change")
	}
	check(t, syscall.Fstat(fd, &e.initial))
	check(t, os.Rename(p, dir+"/old"))
	put(t, p, "other")
	if e.unchanged() || w.Report.Issues != 1 {
		t.Fatal("missed replacement or duplicate")
	}
}

type fakeReader struct {
	names []string
	err   error
}

func (f fakeReader) Readdirnames(int) ([]string, error) { return f.names, f.err }
func TestPartialDirectory(t *testing.T) {
	for _, c := range []struct {
		reader fakeReader
		why    string
	}{
		{fakeReader{[]string{"a"}, errors.New("data must not escape")}, "directory_error"},
		{fakeReader{}, "directory_error"},
		{fakeReader{[]string{"a", "a"}, io.EOF}, "changed"},
		{fakeReader{[]string{"a", "b", "c"}, io.EOF}, "entry_limit"},
		{fakeReader{[]string{"a/b"}, io.EOF}, "directory_error"},
	} {
		if names, why := enumerate(c.reader, 2, 0); why != c.why || names != nil {
			t.Fatal("bad enumeration")
		}
	}
}
func TestShortRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "one")
	put(t, p, "a")
	f, err := os.Open(p)
	check(t, err)
	w := walk{bytesLeft: 32, Result: Result{Report: report.New()}}
	e := entry{id: 1, w: &w, initial: syscall.Stat_t{Size: 2}}
	e.read(f)
	if w.Report.Files != 0 || w.bytesLeft != 30 || w.Report.Issues != 1 || w.Report.Records[0].Kind != "read_error" {
		t.Fatal("partial read")
	}
}
func TestMetadataOnlyGuards(t *testing.T) {
	if _, err := pin(cwd, "bad\x00path"); err == nil {
		t.Fatal("NUL accepted")
	}
	if localFS(-1) {
		t.Fatal("bad fs accepted")
	}
	proc, err := selfDescriptors()
	check(t, err)
	defer syscall.Close(proc)
	if localFS(proc) {
		t.Fatal("procfs accepted")
	}
	for _, item := range []struct {
		st     syscall.Stat_t
		reason string
	}{
		{syscall.Stat_t{Mode: syscall.S_IFIFO}, "special"},
		{syscall.Stat_t{Mode: syscall.S_IFREG, Nlink: 2}, "hardlink"},
	} {
		if f, why := readable(proc, -1, &item.st); f != nil || why != item.reason {
			t.Fatal("bad reopen guard")
		}
	}
	p := t.TempDir() + "/ordinary"
	put(t, p, "normal")
	fd, err := pin(cwd, p)
	check(t, err)
	defer syscall.Close(fd)
	var initial syscall.Stat_t
	check(t, syscall.Fstat(fd, &initial))
	initial.Size++
	if f, why := readable(proc, fd, &initial); f != nil || why != "changed" {
		t.Fatal("stale stat accepted")
	}
}
func TestFilteredEmptyTreeAndLimits(t *testing.T) {
	dir := t.TempDir()
	check(t, os.Mkdir(dir+"/blank\u3000", 0700))
	r := scan(t, dir, 2)
	contains(t, r, "space", "no_files")
	if r.Report.Context != 1 || r.Report.Issues != 1 {
		t.Fatal("wrong empty-tree state")
	}
	w := walk{Result: Result{Report: report.New()}}
	e := entry{w: &w, id: 1}
	e.close(-1)
	if w.Report.Issues != 1 || w.Report.Records[0].Kind != "close_error" {
		t.Fatal("close failure")
	}
}
func TestWorstHumanView(t *testing.T) {
	r := Result{Report: report.New(), positions: make([]Locator, report.MaxEntries+1)}
	r.Report.Files = report.MaxEntries
	r.Report.Entries = report.MaxEntries
	for i := 0; i < report.MaxRecords; i++ {
		id := report.MaxEntries - i
		r.Report.Add(report.Record{ID: id, Scope: report.Content, Kind: "default_ignorable", Level: report.Suspicious, Count: 100000, Offset: 3000000, Line: 1000000, Column: 1000000})
		loc := &r.positions[id]
		loc.Depth = report.MaxDepth
		loc.Dev = ^uint64(0)
		loc.Ino = ^uint64(0)
		for k := range loc.Rank {
			loc.Rank[k] = report.MaxEntries
		}
	}
	r.Report.Finish()
	b, err := r.Human()
	check(t, err)
	if len(b) >= report.MaxHuman {
		t.Fatal("bound")
	}
	t.Logf("long numeric human example=%d bytes", len(b))
	r.positions[report.MaxEntries].Depth++
	if _, err = r.Human(); err == nil {
		t.Fatal("corrupt ordinal")
	}
	r.positions = nil
	if _, err = r.Human(); err == nil {
		t.Fatal("missing IDs")
	}
	r.Report.Schema = "other"
	if _, err = r.Human(); err == nil {
		t.Fatal("invalid report")
	}
}
