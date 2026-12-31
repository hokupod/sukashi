//go:build linux && (amd64 || arm64) && !android

package main

import (
	"fmt"
	"slices"
	"strings"
)

const (
	maxRows    = 96
	maxEntries = 10_000
	maxFile    = 4 << 20
	maxCount   = 69_738_880
	maxID      = 1<<53 - 1
)

var (
	statuses   = []string{"clean", "findings", "incomplete"}
	scopes     = []string{"run", "entry", "name", "content"}
	levels     = []string{"context", "review", "suspicious", "incomplete"}
	runKinds   = strings.Fields("usage unsupported_platform unsupported_kernel descriptor_error internal no_files")
	entryKinds = strings.Fields("unsupported_kernel unavailable changed link hardlink special mount unsupported_filesystem " +
		"entry_limit depth_limit path_limit file_limit total_limit metadata_error directory_error read_error close_error")
	badContent = strings.Fields("invalid_utf8 nul_or_binary unsupported_encoding unsupported_format")
	signals    = []struct{ kinds, allowed []string }{
		{strings.Fields("bidi control separator noncharacter"), []string{"suspicious"}},
		{[]string{"space"}, []string{"review", "context"}},
		{strings.Fields("variation join_control tag bom"), []string{"context", "review", "suspicious"}},
		{strings.Fields("default_ignorable format private_use blank"), []string{"review", "suspicious"}},
	}
)

func signalKinds() []string {
	var kinds []string
	for _, s := range signals {
		kinds = append(kinds, s.kinds...)
	}
	return kinds
}

func allKinds() []string {
	// unsupported_kernel is common to both the run and entry scopes.
	return slices.Concat(runKinds, entryKinds[1:], signalKinds(), badContent)
}

type record struct {
	id                          int
	scope, kind, level          string
	count, offset, line, column int
}

type counts struct{ context, review, suspicious, issues, omitted int }

type document struct {
	status         string
	entries, files int
	counts
	rows []record
}

func state(files int, c counts) string {
	switch {
	case files == 0 || c.issues > 0 || c.omitted > 0:
		return "incomplete"
	case c.context+c.review+c.suspicious > 0:
		return "findings"
	default:
		return "clean"
	}
}

func report(entries, files int, rows ...record) document {
	n := make(map[string]int)
	for _, r := range rows {
		n[r.level] += r.count
	}
	c := counts{n["context"], n["review"], n["suspicious"], n["incomplete"], max(0, len(rows)-maxRows)}
	return document{state(files, c), entries, files, c, rows[:min(len(rows), maxRows)]}
}

func (d document) exit() int { return slices.Index(statuses, d.status) }

func (c counts) fields() string {
	return fmt.Sprintf(`"context":%d,"review":%d,"suspicious":%d,"issues":%d,"omitted":%d`,
		c.context, c.review, c.suspicious, c.issues, c.omitted)
}

func (d document) jsonLine() string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"schema":"sukashi.v1","status":%q,"entries":%d,"files":%d,%s,"records":[`,
		d.status, d.entries, d.files, d.fields())
	for i, r := range d.rows {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":%d,"scope":%q,"kind":%q,"level":%q,"count":%d,"offset":%d,"line":%d,"column":%d}`,
			r.id, r.scope, r.kind, r.level, r.count, r.offset, r.line, r.column)
	}
	b.WriteString("]}\n")
	return b.String()
}

func (d document) header() string {
	return fmt.Sprintf("sukashi.v1 %s entries=%d files=%d context=%d review=%d suspicious=%d issues=%d omitted=%d\n",
		d.status, d.entries, d.files, d.context, d.review, d.suspicious, d.issues, d.omitted) +
		"Static signals only. Human review required. Ordinals require the same frozen root.\n" +
		"id scope level kind count line column offset route device inode\n"
}

func (r record) human(route string, dev, ino uint64) string {
	return fmt.Sprintf("%d %s %s %s %d %d %d %d %s %d %d\n", r.id, r.scope, r.level, r.kind, r.count,
		r.line, r.column, r.offset, route, dev, ino)
}

func listReply(tool string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"resultType":"complete","tools":[%s]}}`+"\n", maxID-1, tool)
}

func (d document) callReply(isError bool) string {
	summary := fmt.Sprintf(`{"schema":"sukashi.summary.v1","status":%q,%s}`, d.status, d.fields())
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":{"resultType":"complete","structuredContent":%s,"content":[{"type":"text","text":%q}],"isError":%t}}`+"\n",
		maxID, summary, summary, isError)
}

func widest(words []string) string {
	return slices.MaxFunc(words, func(a, b string) int { return len(a) - len(b) })
}

// Independent maxima give a conservative bound even when they can't coexist.
// In particular "false" is longer than "true" despite status=incomplete.
func bounds(tool string) {
	row := record{maxEntries, widest(scopes), widest(allKinds()), widest(levels), maxFile, maxFile - 1, maxFile, maxFile}
	c := counts{maxCount, maxCount, maxCount, maxCount, maxCount}
	d := document{widest(statuses), maxEntries, maxEntries, c, slices.Repeat([]record{row}, maxRows)}
	jsonBytes := len(d.jsonLine())
	route := "0" + strings.Repeat(".10000", 32)
	human := len(d.header()) + maxRows*len(row.human(route, ^uint64(0), ^uint64(0)))
	call, list := len(d.callReply(false)), len(listReply(tool))
	require(jsonBytes <= 32768 && human <= 65536 && max(call, list) <= 2048, "output_bounds")
	fmt.Printf("PASS grammar_upper_bytes json=%d human=%d mcp_call=%d mcp_list=%d\n", jsonBytes, human, call, list)
}
