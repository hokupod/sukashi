//go:build linux && (amd64 || arm64) && !android

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// These are fixture facts, including groups beyond the visible record cap.
type row struct {
	id                          int
	scope, kind, level          string
	count, offset, line, column int
}
type outcome struct {
	exit, entries, files int
	rows                 []row
}

func issue(entries, files, id int, kind string) outcome {
	scope := "entry"
	if id == 0 {
		scope = "run"
	}
	return outcome{2, entries, files, []row{{id, scope, kind, "incomplete", 1, 0, 0, 0}}}
}

// Human cases use flat trees. Read the sorted directory independently to
// verify every displayed ordinal, device and inode for this exact fixture.
func (want outcome) render(humanRoot string) string {
	status := [...]string{"clean", "findings", "incomplete"}[want.exit]
	count := map[string]int{}
	for _, r := range want.rows {
		count[r.level] += r.count
	}
	visible := want.rows[:min(len(want.rows), 96)]
	omitted := len(want.rows) - len(visible)
	var buf bytes.Buffer
	if humanRoot == "" {
		fmt.Fprintf(&buf, `{"schema":"sukashi.v1","status":"%s","entries":%d,"files":%d,"context":%d,"review":%d,"suspicious":%d,"issues":%d,"omitted":%d,"records":[`,
			status, want.entries, want.files, count["context"], count["review"], count["suspicious"], count["incomplete"], omitted)
		for i, r := range visible {
			if i > 0 {
				buf.WriteByte(',')
			}
			fmt.Fprintf(&buf, `{"id":%d,"scope":"%s","kind":"%s","level":"%s","count":%d,"offset":%d,"line":%d,"column":%d}`,
				r.id, r.scope, r.kind, r.level, r.count, r.offset, r.line, r.column)
		}
		buf.WriteString("]}\n")
		require(buf.Len() <= 32768, "cli-limit")
		return buf.String()
	}
	names, err := os.ReadDir(humanRoot)
	require(err == nil && len(names) == want.entries-1, "locator-count")
	fmt.Fprintf(&buf, "sukashi.v1 %s entries=%d files=%d context=%d review=%d suspicious=%d issues=%d omitted=%d\n",
		status, want.entries, want.files, count["context"], count["review"], count["suspicious"], count["incomplete"], omitted)
	buf.WriteString("Static signals only. Human review required. Ordinals require the same frozen root.\n")
	buf.WriteString("id scope level kind count line column offset route device inode\n")
	for _, r := range visible {
		info, err := names[r.id-2].Info()
		require(err == nil, "locator-stat")
		stat := info.Sys().(*syscall.Stat_t)
		fmt.Fprintf(&buf, "%d %s %s %s %d %d %d %d 0.%d %d %d\n",
			r.id, r.scope, r.level, r.kind, r.count, r.line, r.column, r.offset, r.id-1, stat.Dev, stat.Ino)
	}
	require(buf.Len() <= 65536, "human-limit")
	return buf.String()
}

func write(path, data string) {
	require(os.WriteFile(path, []byte(data), 0600) == nil, "fixture-write")
}

func directory(parent, name string) string {
	dir := filepath.Join(parent, name)
	require(os.Mkdir(dir, 0700) == nil, "fixture-directory")
	return dir
}

func (s *suite) checkCLI(label string, args []string, want outcome) {
	humanRoot := ""
	if len(args) > 0 && args[0] == "--human" {
		humanRoot = args[2]
	}
	wire := want.render(humanRoot)
	for _, l := range s.launchers {
		l.run(label, args, want.exit, []exchange{{"", wire}}, "")
	}
	s.cliCases++
	if humanRoot == "" {
		s.maxJSON = max(s.maxJSON, len(wire))
	}
}

func (s *suite) cli(work string) {
	tree := directory(work, "tree")
	scan := []string{"--", tree}
	human := []string{"--human", "--", tree}
	run := s.checkCLI
	usage := issue(0, 0, 0, "usage")
	run("no-root", nil, usage)
	run("unknown-option", []string{"--EXTRA_ARG", "NOT_PRIVATE"}, usage)
	run("no-implicit-cwd", []string{"--", "."}, usage)
	run("missing", []string{"--", tree + "/NOT_PRIVATE"}, issue(1, 0, 1, "unavailable"))
	run("empty-tree", scan, issue(1, 0, 0, "no_files"))
	plain := tree + "/probe.txt"
	write(plain, "HELLO_NOTE 日本語 か\u3099\r\n")
	run("clean", scan, outcome{0, 2, 1, nil})
	run("single-file", []string{"--", plain}, outcome{0, 1, 1, nil})
	other := tree + "/say BLUE_NOTE now"
	write(other, "HELLO_NOTE\n\u845b\U000e0100 \u2764\ufe0f \U0001f469\u200d\U0001f4bb")
	ordinary := outcome{1, 3, 2, []row{
		{3, "content", "variation", "context", 2, 14, 2, 2},
		{3, "content", "join_control", "context", 1, 30, 2, 8},
	}}
	run("ordinary-ivs-and-emoji", scan, ordinary)
	run("human-safe", human, ordinary)
	write(other, "a\u200b \u200f \ue000")
	run("review-and-suspicious", scan, outcome{1, 3, 2, []row{
		{3, "content", "default_ignorable", "review", 1, 1, 1, 2},
		{3, "content", "bidi", "suspicious", 1, 5, 1, 4},
		{3, "content", "private_use", "review", 1, 9, 1, 6},
	}})
	for _, test := range []struct {
		label, data, kind string
		offset            int
	}{
		{"invalid-utf8", "\xff", "invalid_utf8", 0},
		{"unsupported-encoding", "\xff\xfea\x00", "unsupported_encoding", 0},
		{"isolated-nul", "\x00", "nul_or_binary", 0},
		{"binary-indicator", "a\x00b", "nul_or_binary", 1},
	} {
		write(other, test.data)
		run(test.label, scan, outcome{2, 3, 1, []row{{3, "content", test.kind, "incomplete", 1, test.offset, 1, 1 + test.offset}}})
	}
	require(os.Truncate(other, 4194305) == nil, "truncate")
	run("file-limit", scan, issue(3, 1, 3, "file_limit"))
	write(other, "ordinary")
	bad := tree + "/BLUE_NOTE\n\x1b\u200e"
	write(bad, "HELLO_NOTE")
	controls := outcome{1, 4, 3, []row{
		{2, "name", "control", "suspicious", 2, 9, 1, 10},
		{2, "name", "bidi", "suspicious", 1, 11, 2, 2},
	}}
	run("control-in-name", scan, controls)
	run("human-control-in-name", human, controls)
	require(os.Remove(bad) == nil, "remove-fixture")
	raw := tree + "/BLUE_NOTE\xff"
	write(raw, "")
	run("invalid-name", scan, outcome{2, 4, 3, []row{{2, "name", "invalid_utf8", "incomplete", 1, 9, 1, 10}}})
	require(os.Remove(raw) == nil, "remove-fixture")
	outside, link := work+"/ordinary-sibling", tree+"/reference"
	write(outside, "a\u200b")
	require(os.Symlink(outside, link) == nil, "link-fixture")
	run("link-not-read", scan, issue(4, 2, 3, "link"))
	run("root-link", []string{"--", link}, issue(1, 0, 1, "link"))
	require(os.Remove(link) == nil && os.Link(outside, link) == nil, "hardlink-fixture")
	run("hardlink-not-read", scan, issue(4, 2, 3, "hardlink"))
	require(os.Remove(link) == nil && syscall.Mkfifo(link, 0600) == nil, "fifo-fixture")
	run("fifo", scan, issue(4, 2, 3, "special"))
	require(os.Remove(link) == nil, "remove-fixture")
	write(tree+"/.gitignore", "*\n")
	write(tree+"/AGENTS.md", "HELLO_NOTE\u200b")
	rows := []row{{3, "content", "default_ignorable", "review", 1, 10, 1, 11}}
	run("repository-hints-ignored", scan, outcome{1, 5, 4, rows})
	for i := range 98 {
		write(fmt.Sprintf("%s/f%03d", tree, i), "\u3000")
		rows = append(rows, row{i + 4, "content", "space", "context", 1, 0, 1, 1})
	}
	clipped := outcome{2, 103, 102, rows}
	run("output-bound", scan, clipped)
	run("human-bound", human, clipped)
	depth := directory(work, "depth")
	nested := depth
	for range 32 {
		nested = directory(nested, "d")
	}
	write(nested+"/b", "ordinary")
	run("depth-limit", []string{"--", depth}, issue(33, 0, 33, "depth_limit"))
	wide := directory(work, "wide")
	for i := range 9999 {
		write(wide+"/"+strconv.Itoa(i), "")
	}
	run("entry-cap-exact", []string{"--", wide}, outcome{0, 10000, 9999, nil})
	write(wide+"/extra", "")
	run("entry-cap-over", []string{"--", wide}, issue(1, 0, 1, "entry_limit"))
	total := directory(work, "total")
	chunk := bytes.Repeat([]byte{'a'}, 4<<20)
	for i := range 16 {
		require(os.WriteFile(total+"/"+strconv.Itoa(i), chunk, 0600) == nil, "total-fixture")
	}
	run("total-exact", []string{"--", total}, outcome{0, 17, 16, nil})
	write(total+"/z", "a")
	run("total-over", []string{"--", total}, issue(18, 16, 18, "total_limit"))
}
