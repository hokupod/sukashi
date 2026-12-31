package main

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

type category int

const (
	variation category = iota
	join
	tag
)

var kinds = [...]string{"variation", "join_control", "tag"}

type signal struct {
	kind                  category
	count, offset, column int
}

type example struct {
	text   string
	groups []signal
}

// Only whole official examples are considered here. No general-purpose
// matcher is needed: every selector, join or tag is contextual in this set.
func examples(rows set, table map[rune]point) ([]example, error) {
	result := make([]example, 0, len(rows))
	for _, text := range slices.Sorted(maps.Keys(rows)) {
		ex := example{text: text}
		var first [len(kinds)]int
		column := 0
		for offset, r := range text {
			column++
			var kind category
			switch table[r].content {
			case "variation\treview":
				kind = variation
			case "join_control\treview":
				kind = join
			case "tag\treview":
				kind = tag
			case "", none:
				continue
			default:
				return nil, invalid
			}
			if first[kind] == 0 {
				ex.groups = append(ex.groups, signal{kind, 0, offset, column})
				first[kind] = len(ex.groups)
			}
			ex.groups[first[kind]-1].count++
		}
		result = append(result, ex)
	}
	return result, nil
}

func sequenceTSV(rows []example) []byte {
	var out bytes.Buffer
	for _, ex := range rows {
		for offset, r := range ex.text {
			if offset > 0 {
				out.WriteByte(' ')
			}
			fmt.Fprint(&out, r)
		}
		var counts [len(kinds)]int
		for _, g := range ex.groups {
			counts[g.kind] = g.count
		}
		fmt.Fprintf(&out, "\t%d\t%d\t%d\n", counts[variation], counts[join], counts[tag])
	}
	return out.Bytes()
}

// Stable ASCII sorting of filenames gives every scope a predictable ID.
func prefix(i int) string { return fmt.Sprintf("%02d ", i) }

func expected(batch []example) ([]byte, int, error) {
	var records bytes.Buffer
	groups, total := 0, 0
	for i, ex := range batch {
		for _, scope := range []string{"name", "content"} {
			extra := 0
			if scope == "name" {
				extra = len(prefix(i))
			}
			for _, g := range ex.groups {
				if groups > 0 {
					records.WriteByte(',')
				}
				fmt.Fprintf(&records, `{"id":%d,"scope":"%s","kind":"%s","level":"context","count":%d,"offset":%d,"line":1,"column":%d}`,
					i+2, scope, kinds[g.kind], g.count, g.offset+extra, g.column+extra)
				groups++
				total += g.count
			}
		}
	}
	status, code := "clean", 0
	if total > 0 {
		status, code = "findings", 1
	}
	body := fmt.Appendf(nil, `{"schema":"sukashi.v1","status":"%s","entries":%d,"files":%d,"context":%d,"review":0,"suspicious":0,"issues":0,"omitted":0,"records":[%s]}`+"\n",
		status, len(batch)+1, len(batch), total, records.Bytes())
	if len(batch) == 0 || len(batch) > 100 || groups > 96 || len(body) > 32768 {
		return nil, 0, invalid
	}
	return body, code, nil
}

func checkBatch(batch []example, scanners []string) error {
	want, code, err := expected(batch)
	if err != nil {
		return err
	}
	root, err := os.MkdirTemp("", "reference-samples-")
	if err != nil {
		return fmt.Errorf("sample directory")
	}
	defer os.RemoveAll(root)
	for i, ex := range batch {
		name := prefix(i) + ex.text
		if os.WriteFile(filepath.Join(root, name), []byte(ex.text), 0600) != nil {
			return fmt.Errorf("sample file %d", i+1)
		}
	}
	for i, exe := range scanners {
		if !check(exe, want, code, "--", root) {
			return fmt.Errorf("scanner %d", i+1)
		}
	}
	return nil
}
