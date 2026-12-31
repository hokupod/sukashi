// Package packagewire is the closed contract for the listed package inputs.
// It deliberately has no field for a path, package identity, URL or digest.
package packagewire

import (
	"bytes"
	"encoding/json"

	"github.com/hokupod/sukashi/report"
)

const (
	Schema   = "sukashi.package.v1"
	Scope    = "listed_artifacts"
	MaxItems = 8
)

type Result struct {
	Schema string `json:"schema"`
	Scope  string `json:"scope"`
	Mode   string `json:"mode"`
	Status string `json:"status"`
	Error  string `json:"error"`
	Items  []Item `json:"items"`
}

type Item struct {
	ID          int            `json:"id"`
	Format      string         `json:"format"`
	Status      string         `json:"status"`
	Problem     string         `json:"problem"`
	Bound       bool           `json:"bound"`
	Reused      bool           `json:"reused"`
	Startup     int            `json:"startup"`
	Uninspected int            `json:"uninspected"`
	Unicode     *report.Report `json:"unicode"`
}

func (i Item) outcome() string {
	if i.Problem != "none" || i.Unicode == nil || i.Uninspected > 0 {
		return report.Incomplete
	}
	if i.Unicode.Status == report.Clean && i.Startup > 0 {
		return report.Findings
	}
	return i.Unicode.Status
}

func (i Item) valid(mode string) bool {
	switch i.Format {
	case "zip", "tgz", "whl", "unknown":
	default:
		return false
	}
	if i.Status != i.outcome() {
		return false
	}
	switch i.Problem {
	case "none":
		if i.Format == "unknown" || i.Unicode == nil || i.Bound != (mode != "inspect") ||
			mode == "npm" && i.Format != "tgz" || mode == "uv" && i.Format != "whl" {
			return false
		}
		if i.Reused && (!i.Bound || i.Status != report.Clean || i.ID == 1) {
			return false
		}
		u := *i.Unicode
		if _, err := report.Encode(u); err != nil || u.Entries > 2048 ||
			i.Startup < 0 || i.Startup > u.Entries || i.Uninspected < 0 ||
			i.Uninspected > u.Entries-u.Files || i.Uninspected > 0 && u.Status != report.Incomplete {
			return false
		}
		return true
	case "input", "unsupported_platform", "limit", "unsupported", "malformed", "special", "path", "duplicate", "metadata", "binding":
		return !i.Bound && !i.Reused && i.Unicode == nil && i.Startup == 0 && i.Uninspected == 0 &&
			(i.Problem != "binding" || mode != "inspect")
	default:
		return false
	}
}

// New derives status only after the entire batch has been visited.
func New(mode string, items []Item) Result {
	r := Result{Schema: Schema, Scope: Scope, Mode: mode, Status: report.Clean, Error: "none", Items: items}
	for j := range items {
		i := &items[j]
		i.ID = j + 1
		i.Status = i.outcome()
		if i.Status == report.Incomplete || r.Status == report.Clean {
			r.Status = i.Status
		}
	}
	return r
}

func Failure(reason string) Result {
	return Result{Schema: Schema, Scope: Scope, Mode: "none", Status: report.Incomplete, Error: reason, Items: []Item{}}
}

func (r Result) valid() bool {
	if r.Schema != Schema || r.Scope != Scope || r.Items == nil || len(r.Items) > MaxItems {
		return false
	}
	switch r.Error {
	case "usage", "lock", "input", "limit", "unsupported_platform", "output_limit", "internal":
		return r.Mode == "none" && len(r.Items) == 0 && r.Status == report.Incomplete
	case "none":
		if len(r.Items) == 0 || r.Mode != "inspect" && r.Mode != "npm" && r.Mode != "uv" {
			return false
		}
	default:
		return false
	}
	expected := report.Clean
	var prior bool
	for j, i := range r.Items {
		if i.ID != j+1 || !i.valid(r.Mode) {
			return false
		}
		if i.Reused && !prior {
			return false
		}
		if i.Status == report.Clean && i.Bound {
			prior = true
		}
		if i.Status == report.Incomplete || expected == report.Clean {
			expected = i.Status
		}
	}
	return expected == r.Status
}

func (r Result) exit() int {
	switch r.Status {
	case report.Clean:
		return 0
	case report.Findings:
		return 1
	default:
		return 2
	}
}

// Encode replaces invalid or oversized batches with one fixed error.
func Encode(r Result) ([]byte, int) {
	if !r.valid() {
		r = Failure("internal")
	}
	b, err := json.Marshal(r)
	if err != nil || len(b)+1 > report.MaxJSON {
		r = Failure("output_limit")
		b, _ = json.Marshal(r)
	}
	return append(b, '\n'), r.exit()
}

// Check consumes the complete, capped stdout of a process with empty stderr.
// A signal, timeout, failed read or extra bytes invalidate the whole capture.
func Check(raw []byte, exit int) (Result, error) {
	var r Result
	if len(raw) > report.MaxJSON || len(raw) == 0 || json.Unmarshal(raw, &r) != nil ||
		!r.valid() || r.exit() != exit {
		return Result{}, report.ErrContract
	}
	b, _ := Encode(r)
	if !bytes.Equal(b, raw) {
		return Result{}, report.ErrContract
	}
	return r, nil
}
