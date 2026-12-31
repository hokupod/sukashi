package packagewire

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/hokupod/sukashi/report"
)

func item(records int) Item {
	r := report.New()
	r.Entries, r.Files = max(1, records), max(1, records)
	for i := 1; i <= records; i++ {
		r.Add(report.Record{ID: i, Scope: report.Content, Kind: "variation", Level: report.Context, Count: 1, Line: 1, Column: 1})
	}
	r.Finish()
	return Item{Format: "zip", Problem: "none", Unicode: &r}
}

func TestBatchOutcomes(t *testing.T) {
	choices := []Item{item(0), item(1), {Format: "zip", Problem: "limit"}}
	for a := range choices {
		for b := range choices {
			for c := range choices {
				data, exit := Encode(New("inspect", []Item{choices[a], choices[b], choices[c]}))
				got, err := Check(data, exit)
				if err != nil || exit != max(a, b, c) || len(got.Items) != 3 || got.Error != "none" {
					t.Fatal("batch state")
				}
			}
		}
	}
	hook := item(0)
	hook.Startup = 1
	_, exit := Encode(New("inspect", []Item{hook}))
	if exit != 1 {
		t.Fatal("startup treated as clean")
	}
}

func TestClosedEnvelope(t *testing.T) {
	good := New("inspect", []Item{item(0)})
	data, code := Encode(good)
	if code != 0 || len(data) > report.MaxJSON {
		t.Fatal("normal output")
	}
	for _, bad := range [][]byte{nil, data[:len(data)-1], append(bytes.Clone(data), ' '), append(bytes.Clone(data), data...),
		bytes.Replace(data, []byte("clean"), []byte("note"), 1),
		bytes.Replace(data, []byte("{"), []byte(`{"label":"note",`), 1),
		bytes.Replace(data, []byte("{"), []byte(`{"status":"clean",`), 1),
		bytes.Replace(data, []byte(`"reused":false`), []byte(`"reused":true`), 1),
		bytes.Replace(data, []byte(`"bound":false`), []byte(`"bound":true`), 1),
		bytes.Replace(data, []byte(`"uninspected":0`), []byte(`"uninspected":1`), 1),
		bytes.Repeat([]byte{' '}, report.MaxJSON+1)} {
		if _, err := Check(bad, 0); err == nil {
			t.Fatal("accepted non-canonical capture")
		}
	}
	if _, err := Check(data, 1); err == nil {
		t.Fatal("exit mismatch")
	}
	for _, change := range []func(*Item){
		func(i *Item) { i.Format = "note" }, func(i *Item) { i.Problem = "note" }, func(i *Item) { i.Status = "note" },
		func(i *Item) { i.ID = 0 }, func(i *Item) { i.Unicode.Records[0].Kind = "note" }, func(i *Item) { i.Unicode.Schema = "note" },
		func(i *Item) { i.Uninspected = int(^uint(0) >> 1) }, func(i *Item) { i.Unicode = nil },
	} {
		r := New("inspect", []Item{item(1)})
		change(&r.Items[0])
		raw, exit := Encode(r)
		if exit != 2 || bytes.Contains(raw, []byte("note")) || !bytes.Contains(raw, []byte(`"error":"internal"`)) {
			t.Fatal("unexpected value escaped")
		}
	}
}

func TestOutputLimit(t *testing.T) {
	list := make([]Item, MaxItems)
	for i := range list {
		list[i] = item(report.MaxRecords)
	}
	data, exit := Encode(New("inspect", list))
	got, err := Check(data, exit)
	if err != nil || exit != 2 || len(data) > report.MaxJSON || got.Error != "output_limit" || len(got.Items) != 0 {
		t.Fatal("output did not fail closed")
	}
	limited, exit := Encode(New("inspect", []Item{item(report.MaxRecords + 1)}))
	got, err = Check(limited, exit)
	if err != nil || exit != 2 || got.Items[0].Unicode.Omitted != 1 {
		t.Fatal("omission did not propagate")
	}
}

func TestSchema(t *testing.T) {
	data, err := os.ReadFile("schema.json")
	if err != nil || !json.Valid(data) {
		t.Fatal("schema")
	}
	for _, text := range []string{Schema, Scope, "../report/schema.json"} {
		if !bytes.Contains(data, []byte(text)) {
			t.Fatal("schema reference")
		}
	}
}
