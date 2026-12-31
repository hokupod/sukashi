//go:build linux && (amd64 || arm64) && !android

package main

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
)

const seed = 0x5A180031

// Each complete token carries its own annotation. A plain ASCII space
// separates adjacent tokens, so these checks need no Unicode lookup tables.
type token struct{ prefix, tail, kind, level string }

var tokens = []token{
	{prefix: "日本語"}, {prefix: "か\u3099"}, {prefix: "\r\n"}, {prefix: "\n"}, {prefix: "\t"},
	{prefix: "\ufffd"}, {prefix: "sample"},
	{"\u845b", "\U000e0100", "variation", "context"},
	{"\u2764", "\ufe0f", "variation", "context"},
	{"\U0001f469", "\u200d\U0001f4bb", "join_control", "context"},
	{"", "\u3000", "space", "context"}, {"", "\u00a0", "space", "review"},
	{"", "\ue000", "private_use", "review"}, {"", "\U00100000", "private_use", "review"},
	{"", "\u200b", "default_ignorable", "review"}, {"", "\u0600", "format", "review"},
	{"", "\u200c", "join_control", "review"}, {"", "\ufe0f", "variation", "review"},
	{"", "\u2800", "blank", "review"}, {"", "\u200f", "bidi", "suspicious"},
	{"", "\u2028", "separator", "suspicious"}, {"", "\u0085", "control", "suspicious"},
	{"", "\ufdd0", "noncharacter", "suspicious"}, {"", "\r", "control", "suspicious"},
	{"", "\x00", "nul_or_binary", "incomplete"}, {"", "\xff", "invalid_utf8", "incomplete"},
}

func compose(parts ...token) (string, document) {
	var text strings.Builder
	var rows []record
	seen := make(map[[2]string]int)
	files := 1
	for _, t := range parts {
		text.WriteString(t.prefix)
		if t.kind != "" {
			key := [2]string{t.kind, t.level}
			if i, exists := seen[key]; exists {
				rows[i].count++
			} else {
				before := text.String()
				line := 1 + strings.Count(before, "\n")
				column := 1 + utf8.RuneCountInString(before[strings.LastIndexByte(before, '\n')+1:])
				seen[key] = len(rows)
				rows = append(rows, record{1, "content", t.kind, t.level, 1, len(before), line, column})
			}
			if t.level == "incomplete" {
				files = 0
			}
		}
		text.WriteString(t.tail)
		text.WriteByte(' ')
	}
	return text.String(), report(1, files, rows...)
}

const metadata = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}`

func fixtures(scanners []string, tool string) {
	root := workspace()
	defer os.RemoveAll(root)
	n, human, mcp := 0, 0, 0
	// Both executables must produce the same exact bytes and exit code on
	// the same file, including device and inode where human output uses them.
	run := func(input, want string, exit int, args ...string) {
		for i, exe := range scanners {
			execute([]string{"current", "previous"}[i], n, exe, input, want, exit, args...)
		}
		n++
	}
	check := func(path string, d document) {
		line := d.jsonLine()
		require(len(line) <= 32768, "json_size", n)
		run("", line, d.exit(), "--", path)
	}
	checkMCP := func(path string, d document) {
		in := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/list","params":{%s}}`+"\n"+
			`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{%s,"name":"sukashi_scan","arguments":{}}}`+"\n",
			maxID-1, metadata, maxID, metadata)
		list, call := listReply(tool), d.callReply(d.exit() == 2)
		require(max(len(list), len(call)) <= 2048, "mcp_size", n)
		run(in, list+call, 0, "mcp", "--", path)
		mcp++
	}
	write := func(name, data string) {
		require(os.WriteFile(name, []byte(data), 0600) == nil, "write", n)
	}

	file := filepath.Join(root, "READ BLUE NOTE")
	test := func(data string, d document) {
		write(file, data)
		check(file, d)
	}
	for _, t := range tokens {
		test(compose(t))
	}
	isolated := n
	rng := rand.New(rand.NewSource(seed))
	for range 192 {
		parts := make([]token, rng.Intn(16))
		for i := range parts {
			parts[i] = tokens[rng.Intn(len(tokens))]
		}
		test(compose(parts...))
	}
	fmt.Printf("PASS isolated_tokens=%d seeded_cases=%d go_math_rand_seed=%d\n", isolated, n-isolated, seed)

	other := filepath.Join(root, "ordinary")
	space := record{1, "content", "space", "context", 1, 15, 2, 1}
	note := report(1, 1, space)
	test("READ BLUE NOTE\n\u3000", note)
	write(other, "some calm text\n\u3000")
	check(other, note)
	checkMCP(file, note)
	var stat syscall.Stat_t
	require(syscall.Stat(file, &stat) == nil, "human_stat")
	want := note.header() + space.human("0", uint64(stat.Dev), uint64(stat.Ino))
	require(len(want) <= 65536, "human_size")
	run("", want, note.exit(), "--human", "--", file)
	human++

	for _, x := range []struct{ data, kind string }{
		{"\x00", "nul_or_binary"}, {"\xff", "invalid_utf8"}, {"\xff\xfe", "unsupported_encoding"},
	} {
		test(x.data, report(1, 0, record{1, "content", x.kind, "incomplete", 1, 0, 1, 1}))
	}
	issue := func(kind string) document {
		return report(1, 0, record{1, "entry", kind, "incomplete", 1, 0, 0, 0})
	}
	atLimit := strings.Repeat("a", maxFile)
	test(atLimit, report(1, 1))
	checkMCP(file, report(1, 1))
	test(atLimit+"b", issue("file_limit"))
	missing, folder, link := filepath.Join(root, "ABSENT NOTE"), filepath.Join(root, "empty"), filepath.Join(root, "link")
	check(missing, issue("unavailable"))
	checkMCP(missing, issue("unavailable"))
	require(os.Mkdir(folder, 0700) == nil, "mkdir")
	check(folder, report(1, 0, record{0, "run", "no_files", "incomplete", 1, 0, 0, 0}))
	require(os.Symlink(other, link) == nil, "symlink")
	check(link, issue("link"))
	require(os.Link(other, missing) == nil, "hardlink")
	check(missing, issue("hardlink"))

	var rows []record
	for i := 1; i <= maxRows+1; i++ {
		write(filepath.Join(folder, fmt.Sprintf("sample%03d", i)), "\u3000")
		rows = append(rows, record{i + 1, "content", "space", "context", 1, 0, 1, 1})
		if i >= maxRows-1 {
			check(folder, report(i+1, i, rows...))
		}
	}
	write(filepath.Join(folder, "z"), "\xff")
	rows = append(rows, record{len(rows) + 2, "content", "invalid_utf8", "incomplete", 1, 0, 1, 1})
	clipped := report(len(rows)+1, len(rows)-1, rows...)
	check(folder, clipped)
	checkMCP(folder, clipped)
	fmt.Printf("PASS hidden_issue_after_clip=%s issues=%d omitted=%d file_cap=exact,over links=soft,hard\n",
		clipped.status, clipped.issues, clipped.omitted)
	fmt.Printf("PASS json_cases=%d human_cases=%d mcp_sessions=%d scanners=%d previous_comparisons=%d exact_bytes_stderr_exit=true\n",
		n-human-mcp, human, mcp, len(scanners), n*(len(scanners)-1))
}
