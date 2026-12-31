//go:build linux && (amd64 || arm64) && !android

package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

func validTriple(scope, kind, level string) bool {
	switch scope {
	case "run":
		return level == "incomplete" && slices.Contains(runKinds, kind)
	case "entry":
		return level == "incomplete" && slices.Contains(entryKinds, kind)
	case "name", "content":
		if level == "incomplete" {
			return kind == "invalid_utf8" || scope == "content" && slices.Contains(badContent, kind)
		}
		if scope == "name" && kind == "bom" && level == "context" {
			return false
		}
		for _, s := range signals {
			if slices.Contains(s.kinds, kind) {
				return slices.Contains(s.allowed, level)
			}
		}
	}
	return false
}

type query struct {
	Wire             string
	Exit             int
	Complete, Stderr bool
}

type checks struct {
	input, expected strings.Builder
	n               int
}

func (c *checks) add(q query, d document, valid bool) {
	require(json.NewEncoder(&c.input).Encode(q) == nil, "query", c.n)
	if !valid || !q.Complete || q.Stderr {
		d = document{status: "incomplete", counts: counts{issues: 1}}
	}
	fmt.Fprintf(&c.expected, "%t\t%s\t%d\t%d\t%d\t%d\t%d\n",
		valid, d.status, d.context, d.review, d.suspicious, d.issues, d.omitted)
	c.n++
}

func (c *checks) vocabulary() int {
	accepted := 0
	for _, scope := range slices.Concat(scopes, []string{"other"}) {
		for _, kind := range append(allKinds(), "other") {
			for _, level := range slices.Concat(levels, []string{"other"}) {
				r := record{id: 1, scope: scope, kind: kind, level: level, count: 1}
				entries, files := 1, 1
				switch scope {
				case "run":
					r.id = 0
					if kind != "no_files" {
						entries = 0
					}
				case "name", "content":
					r.line, r.column = 1, 1
				}
				if level == "incomplete" {
					files = 0
				}
				d := report(entries, files, r)
				if level == "other" {
					d.status = "findings"
				}
				ok := validTriple(scope, kind, level)
				if ok {
					accepted++
				}
				c.add(query{d.jsonLine(), d.exit(), true, false}, d, ok)
			}
		}
	}
	return accepted
}

func (c *checks) bridge() {
	clean := report(1, 1)
	sample := report(1, 1, record{1, "content", "variation", "review", 1, 0, 1, 1})
	blocked := report(1, 0, record{1, "content", "invalid_utf8", "incomplete", 1, 0, 1, 1})
	var many []record
	for n := range maxRows + 1 {
		many = append(many, record{n + 2, "content", "space", "context", 1, 0, 1, 1})
	}
	clipped := report(len(many)+1, len(many), many...)
	for _, d := range []document{clean, sample, blocked, clipped} {
		for code := range 4 {
			for flags := range 4 {
				q := query{d.jsonLine(), code, flags&1 != 0, flags&2 != 0}
				c.add(q, d, code == d.exit())
			}
		}
	}
	raw := sample.jsonLine()
	for _, bad := range []string{strings.TrimSuffix(raw, "\n"), raw + raw, raw + " ", "", strings.Repeat(" ", 32769)} {
		c.add(query{bad, 1, true, false}, sample, false)
	}
	for i, item := range []struct {
		d        document
		from, to string
	}{
		{sample, "{", `{"extra":"NOTE",`},
		{sample, "{", `{"files":1,`},
		{sample, `"id"`, `"ID"`},
		{sample, `"count":1`, `"count":1.0`},
		{sample, "variation", "example"},
		{sample, `"column":1`, `"column":3`},
		{clean, `"entries":1`, `"entries":10001`},
		{clean, `"files":1`, `"files":0`},
		{clean, "sukashi.v1", "other"},
		{sample, `"review":1`, `"review":2`},
		{sample, `"omitted":0`, `"omitted":1`},
		{sample, `"issues":0`, `"issues":1`},
		{clipped, `"omitted":1`, `"omitted":2`},
	} {
		good := item.d.jsonLine()
		bad := strings.Replace(good, item.from, item.to, 1)
		require(bad != good, "mutation", i)
		c.add(query{bad, item.d.exit(), true, false}, item.d, false)
	}
	// Change status and exit together, isolating inconsistent summaries.
	empty := blocked
	empty.rows = nil
	clipped.status = "findings"
	blocked.status = "clean"
	for _, d := range []document{clipped, blocked, empty} {
		c.add(query{d.jsonLine(), d.exit(), true, false}, d, false)
	}
}

func verifyObserver(observer string) {
	var table strings.Builder
	var exits [3]int
	for i := range 1 << 6 {
		flag := func(bit int) int { return i >> bit & 1 }
		status := state(flag(0), counts{flag(1), flag(2), flag(3), flag(4), flag(5)})
		exit := slices.Index(statuses, status)
		exits[exit]++
		fmt.Fprintf(&table, "%d\t%s\t%d\n", i, status, exit)
	}
	execute("states", 0, observer, "", table.String(), 0, "states")
	fmt.Printf("PASS status_vectors=%d clean=%d findings=%d incomplete=%d\n",
		exits[0]+exits[1]+exits[2], exits[0], exits[1], exits[2])
	var c checks
	allowed := c.vocabulary()
	grid := c.n
	c.bridge()
	execute("wire", 0, observer, c.input.String(), c.expected.String(), 0, "wire")
	fmt.Printf("PASS vocabulary_grid=%d one_record_accepted=%d wire_checks=%d\n", grid, allowed, c.n)
}
