//go:build linux && (amd64 || arm64) && !android

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type object = map[string]any

func exact(v any) object        { return object{"const": v} }
func enum(v []string) object    { return object{"type": "string", "enum": v} }
func integer(lo, hi int) object { return object{"type": "integer", "minimum": lo, "maximum": hi} }
func closed(names []string, properties object) object {
	return object{"type": "object", "additionalProperties": false, "required": names, "properties": properties}
}
func rule(condition, consequence object) object {
	return object{"if": object{"properties": condition}, "then": object{"properties": consequence}}
}

var (
	countKeys = strings.Fields("context review suspicious issues omitted")
	rowKeys   = strings.Fields("id scope kind level count offset line column")
)

func recordSchema() object {
	r := closed(rowKeys, object{
		"id": integer(0, maxEntries), "scope": enum(scopes), "kind": enum(allKinds()), "level": enum(levels),
		"count": integer(1, maxFile), "offset": integer(0, maxFile-1), "line": integer(0, maxFile), "column": integer(0, maxFile),
	})
	zero, positive := exact(0), object{"minimum": 1}
	rules := []object{
		rule(object{"scope": exact("run")}, object{
			"id": zero, "offset": zero, "line": zero, "column": zero,
			"level": exact("incomplete"), "kind": enum(runKinds), "count": exact(1)}),
		rule(object{"scope": exact("entry")}, object{
			"id": positive, "offset": zero, "line": zero, "column": zero,
			"level": exact("incomplete"), "kind": enum(entryKinds), "count": exact(1)}),
		rule(object{"scope": enum([]string{"name", "content"})}, object{
			"id": positive, "line": positive, "column": positive,
			"kind": enum(slices.Concat(signalKinds(), badContent))}),
		rule(object{"scope": exact("name")}, object{
			"kind":   enum(append(signalKinds(), "invalid_utf8")),
			"offset": object{"maximum": 254}, "count": object{"maximum": 255},
			"line": object{"maximum": 255}, "column": object{"maximum": 255}}),
		rule(object{"kind": enum(badContent)}, object{"level": exact("incomplete")}),
	}
	for _, s := range signals {
		levels := enum(s.allowed)
		if len(s.allowed) == 1 {
			levels = exact(s.allowed[0])
		}
		rules = append(rules, rule(object{"kind": enum(s.kinds)}, object{"level": levels}))
	}
	r["allOf"] = append(rules, rule(object{"kind": exact("bom"), "level": exact("context")},
		object{"scope": exact("content"), "offset": zero, "count": exact(1)}))
	return r
}

func sharedFields(id string) object {
	props := object{"schema": exact(id), "status": enum(statuses)}
	for _, k := range countKeys {
		props[k] = integer(0, maxCount)
	}
	return props
}

func reportSchema() object {
	props := sharedFields("sukashi.v1")
	props["entries"], props["files"] = integer(0, maxEntries), integer(0, maxEntries)
	props["records"] = object{"type": "array", "maxItems": maxRows, "items": object{"$ref": "#/$defs/record"}}
	s := closed(slices.Concat(strings.Fields("schema status entries files"), countKeys, []string{"records"}), props)
	s["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	s["title"] = "sukashi machine report v1"
	s["description"] = "Structural contract. Also enforce the byte bound, canonical encoding, cross-field checks, clean stderr and exit code with report.Check and a trusted host."
	s["$defs"] = object{"record": recordSchema()}
	zero, positive, nonempty := exact(0), object{"minimum": 1}, object{"minItems": 1}
	s["allOf"] = []object{
		rule(object{"status": exact("clean")}, object{
			"context": zero, "review": zero, "suspicious": zero, "issues": zero, "omitted": zero,
			"entries": positive, "files": positive, "records": object{"maxItems": 0}}),
		rule(object{"status": exact("findings")}, object{
			"issues": zero, "omitted": zero, "files": positive, "records": nonempty}),
		rule(object{"status": exact("incomplete")}, object{"records": nonempty}),
		rule(object{"omitted": positive}, object{"records": object{"minItems": maxRows}, "status": exact("incomplete")}),
	}
	return s
}

func toolSchema() object {
	return object{
		"name":         "sukashi_scan",
		"description":  "Report counts from one startup scan of the pre-authorized frozen tree. Findings require human review.",
		"inputSchema":  object{"type": "object", "properties": object{}, "additionalProperties": false},
		"outputSchema": closed(slices.Concat([]string{"schema", "status"}, countKeys), sharedFields("sukashi.summary.v1")),
	}
}

// Compare every key and condition regardless of key order. These schemas
// contain only plain ASCII strings and unsigned integers. UseNumber preserves
// number spellings. Duplicate keys or escapes increase the compact length.
func compareSchema(data []byte, want object) (string, bool) {
	var got object
	var buf bytes.Buffer
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if json.Compact(&buf, data) != nil || dec.Decode(&got) != nil {
		return "", false
	}
	a, err := json.Marshal(got)
	b, err2 := json.Marshal(want)
	return buf.String(), err == nil && err2 == nil && len(b) == buf.Len() && bytes.Equal(a, b)
}

func schemas(dir string) string {
	words := slices.Concat(strings.Fields("schema status entries files records"), countKeys, rowKeys, statuses, scopes, allKinds(), levels)
	for i, word := range words {
		require(word != "" && strings.Trim(word, "abcdefghijklmnopqrstuvwxyz0123456789_") == "", "vocabulary", i)
	}
	read := func(path string, expected object) string {
		data, err := os.ReadFile(filepath.Join(dir, path))
		value, ok := compareSchema(data, expected)
		require(err == nil && ok, path)
		return value
	}
	read("report/schema.json", reportSchema())
	tool := read("internal/mcp/tool.json", toolSchema())
	fmt.Println("PASS report_schema=exact tool_schema=exact")
	return tool
}
