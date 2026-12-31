// Package bridge is a host-side data adapter. It is NOT an MCP server,
// process launcher or permission check. The host fixes the root and binary.
package bridge

import (
	"bytes"
	"encoding/json"

	"example.invalid/veilscope/report"
)

// Summary is the only data intended for the model in this stricter example.
// Location details remain on the trusted side of the host.
type Summary struct {
	Schema     string `json:"schema"`
	Status     string `json:"status"`
	Context    int    `json:"context"`
	Review     int    `json:"review"`
	Suspicious int    `json:"suspicious"`
	Issues     int    `json:"issues"`
	Omitted    int    `json:"omitted"`
}

const schema = "veilscope.summary.v1"
const ToolName = "veilscope_scan"

func blocked() Summary { return Summary{Schema: schema, Status: report.Incomplete, Issues: 1} }

// AcceptTool is checked BEFORE scanning. A request can select no paths,
// flags, filters or environment. An actual transport must also bound the
// outer JSON-RPC envelope, reject duplicate keys and enforce authorization.
func AcceptTool(name string, arguments []byte) bool {
	if name != ToolName || len(arguments) > 32 {
		return false
	}
	a := bytes.Trim(arguments, " \r\n\t")
	return len(a) >= 2 && a[0] == '{' && a[len(a)-1] == '}' && len(bytes.Trim(a[1:len(a)-1], " \r\n\t")) == 0
}

// Reduce consumes a completed, bounded capture. completed must be false on
// launch/read errors, deadline, signals or overflow. Do not forward stderr.
func Reduce(stdout []byte, exit int, completed, hasStderr bool) Summary {
	if !completed || hasStderr {
		return blocked()
	}
	r, e := report.Check(stdout, exit)
	if e != nil {
		return blocked()
	}
	return Summary{schema, r.Status, r.Context, r.Review, r.Suspicious, r.Issues, r.Omitted}
}

// ToolResult is just a typed result body. It has no protocol framing,
// discovery, request IDs, initialization or transport implementation.
type ToolResult struct {
	Structured Summary `json:"structuredContent"`
	Content    []Text  `json:"content"`
	IsError    bool    `json:"isError"`
}
type Text struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Result never accepts a caller-provided Summary or arbitrary message.
func Result(stdout []byte, exit int, completed, hasStderr bool) ToolResult {
	summary := Reduce(stdout, exit, completed, hasStderr)
	b, _ := json.Marshal(summary)
	return ToolResult{summary, []Text{{"text", string(b)}}, summary.Status == report.Incomplete}
}
