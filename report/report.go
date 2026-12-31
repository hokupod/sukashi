// Package report defines the scanner's closed, text-free wire contract and
// a fail-closed verifier for trusted callers. No process is launched here.
package report

import (
	"bytes"
	"encoding/json"
	"errors"
)

const (
	Schema      = "veilscope.v1"
	MaxRecords  = 96
	MaxJSON     = 32768
	MaxHuman    = 65536
	MaxEntries  = 10000 // including the explicit root
	MaxDepth    = 32
	MaxPath     = 4095
	MaxName     = 255
	MaxFile     = 4 << 20
	MaxTotal    = 64 << 20
	MaxObserved = MaxTotal + MaxName*MaxEntries + 8*MaxEntries + 16

	Clean      = "clean"
	Findings   = "findings"
	Incomplete = "incomplete"
	Context    = "context"
	Review     = "review"
	Suspicious = "suspicious"
	Run        = "run"
	Entry      = "entry"
	Name       = "name"
	Content    = "content"
)

type Record struct {
	ID     int    `json:"id"`
	Scope  string `json:"scope"`
	Kind   string `json:"kind"`
	Level  string `json:"level"`
	Count  int    `json:"count"`
	Offset int    `json:"offset"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}
type Report struct {
	Schema     string   `json:"schema"`
	Status     string   `json:"status"`
	Entries    int      `json:"entries"`
	Files      int      `json:"files"`
	Context    int      `json:"context"`
	Review     int      `json:"review"`
	Suspicious int      `json:"suspicious"`
	Issues     int      `json:"issues"`
	Omitted    int      `json:"omitted"`
	Records    []Record `json:"records"`
}

func New() Report {
	return Report{Schema: Schema, Records: make([]Record, 0, MaxRecords)}
}

func Failure(kind string) Report {
	r := New()
	r.Add(Record{Scope: Run, Kind: kind, Level: Incomplete, Count: 1})
	r.Finish()
	return r
}

// Add consumes one aggregated group. Continue counting after clipping.
func (r *Report) Add(x Record) {
	switch x.Level {
	case Context:
		r.Context += x.Count
	case Review:
		r.Review += x.Count
	case Suspicious:
		r.Suspicious += x.Count
	case Incomplete:
		r.Issues += x.Count
	}
	if len(r.Records) < MaxRecords {
		r.Records = append(r.Records, x)
	} else {
		r.Omitted++
	}
}

func (r Report) status() string {
	if r.Issues != 0 || r.Omitted != 0 || r.Files == 0 {
		return Incomplete
	}
	if r.Context+r.Review+r.Suspicious != 0 {
		return Findings
	}
	return Clean
}
func (r *Report) Finish() { r.Status = r.status() }
func (r Report) Exit() int {
	switch r.Status {
	case Clean:
		return 0
	case Findings:
		return 1
	default:
		return 2
	}
}

func validKind(x Record) bool {
	if x.Level == Incomplete {
		switch x.Scope {
		case Run:
			switch x.Kind {
			case "usage", "unsupported_platform", "unsupported_kernel", "descriptor_error", "internal", "no_files":
				return true
			}
		case Entry:
			switch x.Kind {
			case "unsupported_kernel", "unavailable", "changed", "link", "hardlink", "special", "mount", "unsupported_filesystem", "entry_limit", "depth_limit", "path_limit", "file_limit", "total_limit", "metadata_error", "directory_error", "read_error", "close_error":
				return true
			}
		case Name:
			return x.Kind == "invalid_utf8"
		case Content:
			switch x.Kind {
			case "invalid_utf8", "nul_or_binary", "unsupported_encoding", "unsupported_format":
				return true
			}
		}
		return false
	}
	if x.Scope != Name && x.Scope != Content {
		return false
	}
	switch x.Kind {
	case "bidi", "control", "separator", "noncharacter":
		return x.Level == Suspicious
	case "space":
		return x.Level == Context || x.Level == Review
	case "variation", "join_control", "tag", "bom":
		return x.Level == Context || x.Level == Review || x.Level == Suspicious
	case "default_ignorable", "format", "private_use", "blank":
		return x.Level == Review || x.Level == Suspicious
	}
	return false
}

func (x Record) valid(entries int) bool {
	if !validKind(x) || x.Count < 1 || x.Count > MaxFile || x.ID < 0 || x.ID > entries {
		return false
	}
	if (x.Scope == Run) != (x.ID == 0) {
		return false
	}
	if x.Scope == Run || x.Scope == Entry {
		return x.Count == 1 && x.Offset == 0 && x.Line == 0 && x.Column == 0
	}
	bound := MaxFile
	if x.Scope == Name {
		bound = MaxName
	}
	if x.Offset < 0 || x.Offset >= bound || x.Count > bound-x.Offset || x.Line < 1 || x.Column < 1 || x.Line > bound || x.Column > bound || x.Line+x.Column > x.Offset+2 {
		return false
	}
	if x.Kind == "bom" && x.Level == Context {
		return x.Scope == Content && x.Offset == 0 && x.Count == 1
	}
	if x.Kind == "unsupported_encoding" || x.Kind == "unsupported_format" {
		return x.Offset == 0 && x.Count == 1
	}
	return true
}

func (r Report) valid() bool {
	if r.Schema != Schema || r.Entries < 0 || r.Entries > MaxEntries || r.Files < 0 || r.Files > r.Entries || r.Records == nil || len(r.Records) > MaxRecords {
		return false
	}
	for _, v := range []int{r.Context, r.Review, r.Suspicious, r.Issues, r.Omitted} {
		if v < 0 || v > MaxObserved {
			return false
		}
	}
	if r.Context+r.Review+r.Suspicious+r.Issues > MaxObserved || r.Status != r.status() || (r.Files == 0 && r.Issues == 0) {
		return false
	}
	if r.Omitted != 0 && len(r.Records) != MaxRecords {
		return false
	}
	left := map[string]int{Context: r.Context, Review: r.Review, Suspicious: r.Suspicious, Incomplete: r.Issues}
	type key struct {
		id                 int
		scope, kind, level string
	}
	seen := map[key]bool{}
	for _, x := range r.Records {
		if !x.valid(r.Entries) {
			return false
		}
		k := key{x.ID, x.Scope, x.Kind, x.Level}
		if seen[k] {
			return false
		}
		seen[k] = true
		left[x.Level] -= x.Count
		if left[x.Level] < 0 {
			return false
		}
		if x.Scope == Run && (r.Files != 0 || (x.Kind != "no_files" && (r.Entries != 0 || len(r.Records) != 1)) || (x.Kind == "no_files" && r.Entries == 0)) {
			return false
		}
	}
	rest := 0
	for _, n := range left {
		rest += n
	}
	return (r.Omitted == 0 && rest == 0) || (r.Omitted > 0 && rest >= r.Omitted)
}

var ErrContract = errors.New("invalid scanner response")

// Encode returns exactly one canonical JSON document, including its final LF.
func Encode(r Report) ([]byte, error) {
	if !r.valid() {
		return nil, ErrContract
	}
	raw, err := json.Marshal(r)
	if err != nil || len(raw)+1 > MaxJSON {
		return nil, ErrContract
	}
	return append(raw, '\n'), nil
}

// Check accepts the exact v1 wire representation only. It rejects aliases,
// duplicate keys, any free text, trailing documents and mismatched exits.
// The host must bound the stream before buffering and reject stderr/timeouts.
func Check(raw []byte, exit int) (Report, error) {
	var r Report
	if len(raw) > MaxJSON || len(raw) == 0 || json.Unmarshal(raw, &r) != nil || r.Exit() != exit {
		return Report{}, ErrContract
	}
	canonical, err := Encode(r)
	if err != nil || !bytes.Equal(raw, canonical) {
		return Report{}, ErrContract
	}
	return r, nil
}
