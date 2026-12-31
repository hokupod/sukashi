//go:build linux && (amd64 || arm64) && !android

package scan

import (
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"syscall"

	"github.com/hokupod/sukashi/internal/policy"
	"github.com/hokupod/sukashi/report"
)

type walk struct {
	Result
	root, proc           int
	remaining, bytesLeft int
	buf                  []byte
	stop                 bool
}
type entry struct {
	w           *walk
	id, dir, fd int
	name        string // absolute for root, root-relative for everything else
	initial     syscall.Stat_t
	seen        map[string]bool
}

func platformScan(root string) Result {
	proc, err := selfDescriptors()
	if err != nil {
		return Failure("descriptor_error")
	}
	w := walk{Result: Result{Report: report.New(), positions: []Locator{{}}}, proc: proc, root: -1, remaining: report.MaxEntries - 1, bytesLeft: report.MaxTotal}
	w.visit(root, Locator{})
	if syscall.Close(proc) != nil {
		return Failure("descriptor_error")
	}
	if w.Report.Files == 0 && w.Report.Issues == 0 {
		w.Report.Add(report.Record{Scope: report.Run, Kind: "no_files", Level: report.Incomplete, Count: 1})
	}
	w.Report.Finish()
	return w.Result
}

func (e *entry) issue(kind string) {
	if e.seen == nil {
		e.seen = make(map[string]bool)
	}
	if !e.seen[kind] {
		e.seen[kind] = true
		e.w.Report.Add(report.Record{ID: e.id, Scope: report.Entry, Kind: kind, Level: report.Incomplete, Count: 1})
	}
}
func (e *entry) close(fd int) {
	if syscall.Close(fd) != nil {
		e.issue("close_error")
	}
}

// Check both the pinned object and the namespace binding. This is a change
// detector, not an atomic snapshot of a mutable tree.
func (e *entry) unchanged() bool {
	var after syscall.Stat_t
	if syscall.Fstat(e.fd, &after) != nil || !same(&e.initial, &after) {
		e.issue("changed")
		return false
	}
	other, err := pin(e.dir, e.name)
	if err != nil {
		e.issue("changed")
		return false
	}
	defer e.close(other)
	if syscall.Fstat(other, &after) != nil || !same(&e.initial, &after) {
		e.issue("changed")
		return false
	}
	return true
}

func (w *walk) visit(name string, loc Locator) {
	w.Report.Entries++
	id := w.Report.Entries
	w.positions = append(w.positions, loc)
	e := entry{w: w, id: id, dir: w.root, name: name}
	if id == 1 {
		e.dir = cwd
	}
	base := path.Base(name)
	if len(base) > report.MaxName || len(name) > report.MaxPath {
		e.issue("path_limit")
		return
	}
	policy.Inspect(&w.Report, id, report.Name, []byte(base))
	fd, err := pin(e.dir, name)
	if err != nil {
		switch err {
		case syscall.ELOOP:
			e.issue("link")
		case syscall.EXDEV:
			e.issue("mount")
		case syscall.ENOSYS:
			e.issue("unsupported_kernel")
		case syscall.EAGAIN:
			e.issue("changed")
		default:
			e.issue("unavailable")
		}
		return
	}
	e.fd = fd
	defer e.close(fd)
	if syscall.Fstat(fd, &e.initial) != nil {
		e.issue("metadata_error")
		return
	}
	s := &e.initial
	w.positions[id].Dev = s.Dev
	w.positions[id].Ino = s.Ino
	typ := s.Mode & syscall.S_IFMT
	switch typ {
	case syscall.S_IFLNK:
		e.issue("link")
		return
	case syscall.S_IFDIR:
	case syscall.S_IFREG:
		if s.Nlink != 1 {
			e.issue("hardlink")
			return
		}
		if s.Size < 0 || s.Size > report.MaxFile {
			e.issue("file_limit")
			return
		}
		if s.Size > int64(w.bytesLeft) {
			e.issue("total_limit")
			return
		}
	default:
		e.issue("special")
		return
	}
	if id == 1 {
		if !localFS(fd) {
			e.issue("unsupported_filesystem")
			return
		}
		w.root = fd
	}
	f, why := readable(w.proc, fd, s)
	if why != "" {
		e.issue(why)
		return
	}
	if typ == syscall.S_IFREG {
		e.read(f)
		return
	}
	names, why := enumerate(f, w.remaining, loc.Depth)
	if err := f.Close(); err != nil {
		e.issue("close_error")
	}
	if why != "" {
		e.issue(why)
		if why == "entry_limit" {
			w.stop = true
		}
		return
	}
	if !e.unchanged() {
		return
	}
	// Reserve all siblings before descending. Memory and visits are bounded
	// across the entire tree, even if every directory is wide.
	w.remaining -= len(names)
	for i, child := range names {
		if w.stop {
			break
		}
		sub := loc
		sub.Rank[loc.Depth] = uint16(i + 1)
		sub.Depth++
		rel := child
		if id != 1 {
			rel = name + "/" + child
		}
		w.visit(rel, sub)
	}
	e.unchanged()
}

type namesReader interface{ Readdirnames(int) ([]string, error) }

func enumerate(f namesReader, remaining, depth int) ([]string, string) {
	var names []string
	for {
		n := min(128, remaining-len(names)+1)
		if depth >= report.MaxDepth {
			n = 1
		}
		batch, err := f.Readdirnames(n)
		if err != nil && err != io.EOF || err == nil && len(batch) == 0 {
			return nil, "directory_error"
		}
		if depth >= report.MaxDepth && len(batch) > 0 {
			return nil, "depth_limit"
		}
		if len(names)+len(batch) > remaining {
			return nil, "entry_limit"
		}
		for _, s := range batch {
			if s == "" || s == "." || s == ".." || strings.ContainsAny(s, "/\x00") {
				return nil, "directory_error"
			}
		}
		names = append(names, batch...)
		if err == io.EOF {
			break
		}
	}
	sort.Strings(names)
	for i := 1; i < len(names); i++ {
		if names[i] == names[i-1] {
			return nil, "changed"
		}
	}
	return names, ""
}

func (e *entry) read(f *os.File) {
	w := e.w
	size := int(e.initial.Size)
	w.bytesLeft -= size // charge attempted bytes even on a short read
	if size > len(w.buf) {
		w.buf = make([]byte, report.MaxFile)
	}
	b := w.buf[:size]
	_, err := io.ReadFull(f, b)
	if f.Close() != nil {
		e.issue("close_error")
	}
	if err != nil {
		e.issue("read_error")
		return
	}
	if !e.unchanged() {
		return
	}
	if policy.Inspect(&w.Report, e.id, report.Content, b) {
		w.Report.Files++
	}
}
