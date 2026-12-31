package report

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func fixture() Report {
	r := New()
	r.Entries = 2
	r.Files = 1
	r.Add(Record{ID: 2, Scope: Content, Kind: "variation", Level: Review, Count: 1, Offset: 3, Line: 1, Column: 2})
	r.Finish()
	return r
}

func TestCanonicalWire(t *testing.T) {
	r := fixture()
	b, e := Encode(r)
	if e != nil {
		t.Fatal(e)
	}
	want := "{\"schema\":\"veilscope.v1\",\"status\":\"findings\",\"entries\":2,\"files\":1,\"context\":0,\"review\":1,\"suspicious\":0,\"issues\":0,\"omitted\":0,\"records\":[{\"id\":2,\"scope\":\"content\",\"kind\":\"variation\",\"level\":\"review\",\"count\":1,\"offset\":3,\"line\":1,\"column\":2}]}\n"
	if string(b) != want {
		t.Fatal("wire format changed")
	}
	if v, e := Check(b, 1); e != nil || !reflect.DeepEqual(v, r) {
		t.Fatal(e)
	}
	if _, e := Check(b, 0); e == nil {
		t.Fatal("wrong exit")
	}
}
func TestRejectUntrustedWire(t *testing.T) {
	b, _ := Encode(fixture())
	raw := string(b)
	samples := []string{"", "null", raw + raw, raw + " ", strings.TrimSpace(raw), strings.Repeat(" ", MaxJSON+1),
		strings.Replace(raw, "{", "{\"note\":\"text\",", 1),
		strings.Replace(raw, "{", "{\"files\":1,", 1),
		strings.Replace(raw, "\"kind\":", "\"kind\":\"bom\",\"kind\":", 1),
		strings.Replace(raw, "variation", "unknown", 1),
		strings.Replace(raw, "variation", "\\u0076ariation", 1),
		strings.Replace(raw, "variation", "\u200b", 1),
		strings.Replace(raw, "review\":1", "review\":0", 1),
		strings.Replace(raw, "findings", "clean", 1),
		strings.Replace(raw, "column\":2", "column\":9", 1),
		strings.Replace(raw, "id\":2", "id\":3", 1),
		strings.Replace(raw, "\"id\"", "\"ID\"", 1),
		strings.Replace(raw, "count\":1", "count\":1.0", 1),
		strings.Replace(raw, "count\":1", "count\":-1", 1)}
	for i, x := range samples {
		if _, e := Check([]byte(x), 1); e == nil {
			t.Fatalf("accepted sample %d", i)
		}
	}
}
func TestBoundAndSummary(t *testing.T) {
	r := New()
	r.Files = MaxEntries
	r.Entries = MaxEntries
	for i := 0; i < MaxRecords+3; i++ {
		r.Add(Record{ID: MaxEntries - i, Scope: Content, Kind: "default_ignorable", Level: Suspicious, Count: 100000, Offset: 3000000, Line: 1000000, Column: 1000000})
	}
	r.Finish()
	b, e := Encode(r)
	if e != nil || len(b) > MaxJSON || r.Exit() != 2 || r.Omitted != 3 || r.Suspicious != (MaxRecords+3)*100000 {
		t.Fatal("limits", e)
	}
	if v, e := Check(b, 2); e != nil || len(v.Records) != MaxRecords {
		t.Fatal(e)
	}
	t.Logf("max group count example=%d bytes", len(b))
}
func TestDenyBadRecords(t *testing.T) {
	for i, mutate := range []func(*Report){
		func(r *Report) { r.Records = nil }, func(r *Report) { r.Files = 0 }, func(r *Report) { r.Schema = "other" },
		func(r *Report) { r.Omitted = 1 }, func(r *Report) { r.Records[0].Count = 0 },
		func(r *Report) { r.Records[0].Scope = Run }, func(r *Report) { r.Records[0].Scope = "other" },
		func(r *Report) { r.Records[0].Level = "other" }, func(r *Report) { r.Records[0].Kind = "external message" },
		func(r *Report) { r.Records[0].Offset = MaxFile }, func(r *Report) { r.Records[0].Kind = "bidi" },
		func(r *Report) { r.Records[0].ID = 0 }, func(r *Report) { r.Review = MaxObserved + 1 },
		func(r *Report) { r.Add(r.Records[0]) }, func(r *Report) { r.Records[0].Column = 0 },
		func(r *Report) { r.Records[0].Scope = Name; r.Records[0].Offset = MaxName },
		func(r *Report) {
			r.Records[0].Kind = "unsupported_encoding"
			r.Records[0].Level = Incomplete
			r.Review = 0
			r.Issues = 1
			r.Finish()
		},
	} {
		r := fixture()
		mutate(&r)
		if _, e := Encode(r); e == nil {
			t.Fatalf("accepted mutation %d", i)
		}
	}
}
func TestRunFailure(t *testing.T) {
	for _, s := range []string{"usage", "unsupported_platform", "descriptor_error", "internal"} {
		r := Failure(s)
		b, e := Encode(r)
		if e != nil || !json.Valid(b) || r.Exit() != 2 || !bytes.HasSuffix(b, []byte("\n")) {
			t.Fatal(s)
		}
	}
	if _, e := Encode(Failure("input text")); e == nil {
		t.Fatal("reflected text")
	}
}

func TestSchemaVocabulary(t *testing.T) {
	var schema struct {
		Required   []string
		Properties map[string]struct {
			Maximum, MaxItems int
			Const             string
		}
		Defs map[string]struct {
			Required   []string
			Properties map[string]struct {
				Enum    []string
				Maximum int
			}
		} `json:"$defs"`
	}
	b, err := os.ReadFile("schema.json")
	if err != nil || json.Unmarshal(b, &schema) != nil {
		t.Fatal("missing schema")
	}
	if schema.Properties["records"].MaxItems != MaxRecords || schema.Properties["entries"].Maximum != MaxEntries || schema.Properties["issues"].Maximum != MaxObserved || schema.Properties["schema"].Const != Schema {
		t.Fatal("schema constants drift")
	}
	expectedFields := func(typ reflect.Type, fields []string) {
		if typ.NumField() != len(fields) {
			t.Fatal("schema fields missing")
		}
		for i, k := range fields {
			if typ.Field(i).Tag.Get("json") != k {
				t.Fatal("field mismatch")
			}
		}
	}
	expectedFields(reflect.TypeOf(Report{}), schema.Required)
	def := schema.Defs["record"]
	expectedFields(reflect.TypeOf(Record{}), def.Required)
	if def.Properties["count"].Maximum != MaxFile {
		t.Fatal("file constant")
	}
	seen := map[string]bool{}
	for _, kind := range def.Properties["kind"].Enum {
		if seen[kind] {
			t.Fatal("duplicate kind")
		}
		for _, scope := range def.Properties["scope"].Enum {
			for _, level := range def.Properties["level"].Enum {
				if validKind(Record{Kind: kind, Scope: scope, Level: level}) {
					seen[kind] = true
				}
			}
		}
		if !seen[kind] {
			t.Fatal("unreachable kind", kind)
		}
	}
	if len(seen) < 35 {
		t.Fatal("vocabulary incomplete")
	}
}
