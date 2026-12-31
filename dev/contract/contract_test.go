//go:build linux && (amd64 || arm64) && !android

package main

import (
	"io"
	"strings"
	"testing"
)

func TestOutputMatch(t *testing.T) {
	for i, tt := range []struct {
		want, stream string
		ok           bool
	}{
		{"line\n", "line\n", true},
		{"line\n", "line", false},
		{"line\n", "line\nextra", false},
		{"line\n", "LINE\n", false},
		{"", "", true},
		{"", "\n", false},
	} {
		for width := 1; width <= len(tt.stream)+1; width++ {
			m := &match{left: tt.want}
			_, err := io.CopyBuffer(m, struct{ io.Reader }{strings.NewReader(tt.stream)}, make([]byte, width))
			if (err == nil && !m.bad && m.left == "") != tt.ok {
				t.Fatalf("stream %d chunk %d", i, width)
			}
		}
	}
}

func TestClosedSchema(t *testing.T) {
	want := closed([]string{"x"}, object{"x": integer(0, 1)})
	for i, raw := range []string{
		`{"type":"object","properties":{"x":{"minimum":0,"type":"integer","maximum":1}},"required":["x"],"additionalProperties":false}`,
		`{"type":"object","properties":{"x":{"minimum":0,"type":"integer","maximum":1,"maximum":1}},"required":["x"],"additionalProperties":false}`,
		`{"type":"object","properties":{"x":{"minimum":0,"type":"integer","maximum":2}},"required":["x"],"additionalProperties":false}`,
		`{"type":"object","properties":{"x":{"minimum":0,"type":"integer","maximum":1}},"required":["x"],"additionalProperties":true}`,
	} {
		if _, ok := compareSchema([]byte(raw), want); ok != (i == 0) {
			t.Fatalf("schema variant %d", i)
		}
	}
}

func TestExactSchemaIntegers(t *testing.T) {
	want := object{"maximum": 10000}
	for _, number := range []string{"10000", "1.0e4", "1e4", "10000.0"} {
		_, ok := compareSchema([]byte(`{"maximum":`+number+`}`), want)
		if ok != (number == "10000") {
			t.Fatal("schema integer spelling")
		}
	}
}

func TestAnnotatedPositions(t *testing.T) {
	space := token{"", "\u3000", "space", "context"}
	invalid := token{"", "\xff", "invalid_utf8", "incomplete"}
	_, got := compose(token{prefix: "か\u3099"}, token{prefix: "\r\n"}, invalid, space, space)
	want := record{1, "content", "space", "context", 2, 12, 2, 4}
	if len(got.rows) != 2 || got.rows[1] != want || got.context != 2 || got.issues != 1 || got.exit() != 2 {
		t.Fatal("LF, byte and scalar positions or grouping")
	}
}

func TestIssueBeyondOutputLimit(t *testing.T) {
	rows := make([]record, 97)
	for i := range rows {
		rows[i] = record{i + 2, "content", "space", "context", 1, 0, 1, 1}
	}
	rows[96] = record{98, "content", "invalid_utf8", "incomplete", 1, 0, 1, 1}
	got := report(98, 96, rows...)
	if len(got.rows) != 96 || got.exit() != 2 || got.context != 96 || got.omitted != 1 || got.issues != 1 {
		t.Fatal("omitted issue lost")
	}
}
