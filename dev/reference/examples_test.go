package main

import (
	"testing"
)

func TestRegisteredExample(t *testing.T) {
	table := classify(map[string][]rune{"Variation_Selector": {0xFE0F}, "Join_Control": {0x200D}})
	ex, err := examples(set{"\U0001F468\u200D\u2764\uFE0F\u200D\U0001F468": true}, table)
	if err != nil || len(ex) != 1 {
		t.Fatal("registered example")
	}
	if string(sequenceTSV(ex)) != "128104 8205 10084 65039 8205 128104\t1\t2\t0\n" {
		t.Fatal("sequence membership or groups")
	}
	if len(ex[0].groups) != 2 || ex[0].groups[0] != (signal{join, 2, 4, 2}) || ex[0].groups[1] != (signal{variation, 1, 10, 4}) {
		t.Fatal("first positions")
	}
}

func TestRegisteredWire(t *testing.T) {
	table := classify(map[string][]rune{"Variation_Selector": {0xFE0F}})
	for _, tc := range []struct {
		text string
		code int
		wire string
	}{
		{"\u231A", 0, `{"schema":"sukashi.v1","status":"clean","entries":2,"files":1,"context":0,"review":0,"suspicious":0,"issues":0,"omitted":0,"records":[]}`},
		{"\u2764\uFE0F", 1, `{"schema":"sukashi.v1","status":"findings","entries":2,"files":1,"context":2,"review":0,"suspicious":0,"issues":0,"omitted":0,"records":[{"id":2,"scope":"name","kind":"variation","level":"context","count":1,"offset":6,"line":1,"column":5},{"id":2,"scope":"content","kind":"variation","level":"context","count":1,"offset":3,"line":1,"column":2}]}`},
	} {
		ex, err := examples(set{tc.text: true}, table)
		if err != nil {
			t.Fatal(err)
		}
		wire, code, err := expected(ex)
		if err != nil || code != tc.code || string(wire) != tc.wire+"\n" {
			t.Fatalf("example status %d", tc.code)
		}
	}
}
