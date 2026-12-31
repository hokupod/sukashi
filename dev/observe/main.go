//go:build sukashi_oracle

// Command observe emits finite views of Go's public Unicode data and contract.
// Development-only. Never accepts file paths or repository contents.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"unicode/utf8"

	"github.com/hokupod/sukashi/bridge"
	"github.com/hokupod/sukashi/internal/policy"
	"github.com/hokupod/sukashi/internal/ucd"
	"github.com/hokupod/sukashi/report"
)

type result struct{ kind, level string }
type row struct {
	flags         ucd.Flags
	content, name result
}

func isolated(r rune, scope string) result {
	if !utf8.ValidRune(r) || scope == report.Name && (r == 0 || r == '/') {
		return result{"excluded", "excluded"}
	}
	var out report.Report
	ok := policy.Inspect(&out, 1, scope, []byte(string(r)))
	if ok && len(out.Records) == 0 {
		return result{"-", "-"}
	}
	if len(out.Records) != 1 {
		panic("unexpected record count")
	}
	x := out.Records[0]
	if x.ID != 1 || x.Offset != 0 || x.Count != 1 || x.Scope != scope ||
		x.Line != 1 || x.Column != 1 || ok == (x.Level == report.Incomplete) {
		panic("isolated position or coverage mismatch")
	}
	return result{x.Kind, x.Level}
}

func positions(w io.Writer) {
	var prev row
	start := rune(0)
	emit := func(end rune) {
		fmt.Fprintf(w, "%d\t%d\t%d\t%s\t%s\t%s\t%s\n", start, end, prev.flags,
			prev.content.kind, prev.content.level, prev.name.kind, prev.name.level)
	}
	for r := rune(0); r <= utf8.MaxRune; r++ {
		got := row{ucd.Properties(r), isolated(r, report.Content), isolated(r, report.Name)}
		if r > 0 && prev != got {
			emit(r - 1)
			start = r
		}
		prev = got
	}
	emit(utf8.MaxRune)
}

func countContext(seq []rune, scope string) [3]int {
	var out report.Report
	if !policy.Inspect(&out, 1, scope, []byte(string(seq))) {
		panic("incomplete registered sequence")
	}
	var counts [3]int
	for _, x := range out.Records {
		if x.Level != report.Context || x.Scope != scope || x.Count <= 0 || x.ID != 1 {
			panic("unexpected registered classification")
		}
		switch x.Kind {
		case "variation":
			counts[0] += x.Count
		case "join_control":
			counts[1] += x.Count
		case "tag":
			counts[2] += x.Count
		default:
			panic("unexpected registered group")
		}
	}
	return counts
}

func sequences(w io.Writer, visit func(func([]rune))) {
	visit(func(seq []rune) {
		n := countContext(seq, report.Content)
		if n != countContext(seq, report.Name) {
			panic("scope mismatch")
		}
		for i, r := range seq {
			if i > 0 {
				fmt.Fprint(w, " ")
			}
			fmt.Fprint(w, r)
		}
		fmt.Fprintf(w, "\t%d\t%d\t%d\n", n[0], n[1], n[2])
	})
}

func states(w io.Writer) {
	for i := 0; i < 64; i++ {
		r := report.Report{Files: i & 1, Context: i >> 1 & 1, Review: i >> 2 & 1,
			Suspicious: i >> 3 & 1, Issues: i >> 4 & 1, Omitted: i >> 5 & 1}
		r.Finish()
		fmt.Fprintf(w, "%d\t%s\t%d\n", i, r.Status, r.Exit())
	}
}

func wire(w io.Writer) {
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var q struct {
			Wire             string
			Exit             int
			Complete, Stderr bool
		}
		if json.Unmarshal(in.Bytes(), &q) != nil {
			panic("bad synthetic query")
		}
		b := []byte(q.Wire)
		_, err := report.Check(b, q.Exit)
		s := bridge.Reduce(b, q.Exit, q.Complete, q.Stderr)
		fmt.Fprintf(w, "%t\t%s\t%d\t%d\t%d\t%d\t%d\n", err == nil, s.Status, s.Context, s.Review, s.Suspicious, s.Issues, s.Omitted)
	}
	if in.Err() != nil {
		panic("test stream error")
	}
}

func main() {
	if len(os.Args) != 2 {
		os.Exit(2)
	}
	w := bufio.NewWriter(os.Stdout)
	switch os.Args[1] {
	case "positions":
		positions(w)
	case "pairs":
		sequences(w, ucd.EachPair)
	case "emoji":
		sequences(w, ucd.EachEmoji)
	case "states":
		states(w)
	case "wire":
		wire(w)
	default:
		os.Exit(2)
	}
	if w.Flush() != nil {
		os.Exit(2)
	}
}
