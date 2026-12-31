// Package bridge is a host-side data adapter. It is NOT an MCP server,
// process launcher or permission check. The host fixes the root and binary.
package bridge

import (
	"encoding/json"

	"github.com/hokupod/sukashi/report"
)

// Summary is the only data intended for the model by the stdio server.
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

const schema = "sukashi.summary.v1"
const ToolName = "sukashi_scan"

func blocked() Summary { return Summary{Schema: schema, Status: report.Incomplete, Issues: 1} }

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

// ToolResult is the immutable payload shared by both protocol profiles.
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
