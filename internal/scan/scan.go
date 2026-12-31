// Package scan is the one filesystem entry point. All paths are supplied by a
// trusted caller. Directory names are data, never configuration.
package scan

import (
	"bytes"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/hokupod/sukashi/report"
)

// Locator contains only numeric ordinals and local filesystem metadata.
// These are used for a separate, human-only view of an immutable snapshot.
type Locator struct {
	Rank     [report.MaxDepth]uint16
	Depth    int
	Dev, Ino uint64
}
type Result struct {
	Report    report.Report
	positions []Locator
}

func Failure(kind string) Result { return Result{Report: report.Failure(kind)} }

// Scan requires a single literal, canonical, absolute non-root path. No cwd,
// tilde, glob, environment, ancestor discovery or implicit ignore processing.
func Scan(root string) Result {
	if !validRoot(root) {
		return Failure("usage")
	}
	return platformScan(root)
}

func validRoot(root string) bool {
	return len(root) <= report.MaxPath && path.IsAbs(root) && root != "/" &&
		strings.IndexByte(root, 0) < 0 && root == path.Clean(root) && len(path.Base(root)) <= report.MaxName
}

// ReadRegular pins one explicitly authorised file for offline package checks.
// The result is usable only when the read and all descriptor checks succeeded.
func ReadRegular(root string, limit int) ([]byte, string) {
	if !validRoot(root) || limit < 0 || limit > report.MaxTotal {
		return nil, "input"
	}
	return platformRead(root, limit)
}

// Human uses one-based raw-byte sort ranks. It never prints a name, a
// snippet, a raw character, a code point, or a system error.
func (r Result) Human() ([]byte, error) {
	if _, e := report.Encode(r.Report); e != nil {
		return nil, e
	}
	var b bytes.Buffer
	s := r.Report
	fmt.Fprintf(&b, "sukashi.v1 %s entries=%d files=%d context=%d review=%d suspicious=%d issues=%d omitted=%d\n", s.Status, s.Entries, s.Files, s.Context, s.Review, s.Suspicious, s.Issues, s.Omitted)
	fmt.Fprintln(&b, "Static signals only. Human review required. Ordinals require the same frozen root.")
	fmt.Fprintln(&b, "id scope level kind count line column offset route device inode")
	for _, x := range s.Records {
		var l Locator
		if x.ID > 0 {
			if x.ID >= len(r.positions) {
				return nil, report.ErrContract
			}
			l = r.positions[x.ID]
		}
		if l.Depth < 0 || l.Depth > report.MaxDepth {
			return nil, report.ErrContract
		}
		route := "0"
		for _, v := range l.Rank[:l.Depth] {
			route += "." + strconv.Itoa(int(v))
		}
		fmt.Fprintf(&b, "%d %s %s %s %d %d %d %d %s %d %d\n", x.ID, x.Scope, x.Level, x.Kind, x.Count, x.Line, x.Column, x.Offset, route, l.Dev, l.Ino)
	}
	if b.Len() > report.MaxHuman {
		return nil, report.ErrContract
	}
	return b.Bytes(), nil
}
