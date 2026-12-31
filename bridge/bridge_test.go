package bridge

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/hokupod/sukashi/report"
)

func TestToolHasNoArguments(t *testing.T) {
	if !AcceptTool(ToolName, []byte(" { }\n")) {
		t.Fatal("expected empty object")
	}
	for _, s := range []string{"", "null", "[]", "{}{}", "{\"path\":\"a\"}", "{\"human\":true}", "{\"args\":[]}"} {
		if AcceptTool(ToolName, []byte(s)) {
			t.Fatal("accepted parameters")
		}
	}
	if AcceptTool("other", []byte("{}")) {
		t.Fatal("wrong tool")
	}
}
func TestOnlyTrustedSummary(t *testing.T) {
	r := report.New()
	r.Entries = 2
	r.Files = 1
	r.Finish()
	wire, _ := report.Encode(r)
	if Reduce(wire, 0, true, false).Status != report.Clean {
		t.Fatal("clean")
	}
	r.Add(report.Record{ID: 2, Scope: report.Content, Kind: "variation", Level: report.Context, Count: 1, Offset: 2, Line: 1, Column: 3})
	r.Finish()
	wire, _ = report.Encode(r)
	x := Result(wire, 1, true, false)
	if x.Structured.Status != report.Findings || x.Structured.Context != 1 || x.IsError {
		t.Fatal("finding")
	}
	data, _ := json.Marshal(x)
	if bytes.Contains(data, []byte("variation")) || bytes.Contains(data, []byte("offset")) || bytes.Contains(data, []byte("records")) {
		t.Fatal("location disclosed")
	}
	var fromText Summary
	if json.Unmarshal([]byte(x.Content[0].Text), &fromText) != nil || fromText != x.Structured {
		t.Fatal("two incompatible views")
	}
	for _, s := range []Summary{Reduce(wire, 1, false, false), Reduce(wire, 1, true, true), Reduce(wire, 0, true, false), Reduce(nil, 1, true, false), Reduce(make([]byte, report.MaxJSON+1), 0, true, false)} {
		if s != blocked() {
			t.Fatal("must block")
		}
	}
	y := Result([]byte("PRIVATE_NOTE"), 2, true, true)
	data, _ = json.Marshal(y)
	if !y.IsError || y.Structured != blocked() || bytes.Contains(data, []byte("PRIVATE_NOTE")) {
		t.Fatal("error reflected")
	}
}
