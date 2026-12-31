package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/hokupod/sukashi/bridge"
	"github.com/hokupod/sukashi/report"
)

func TestDefinition(t *testing.T) {
	var spec struct {
		Name        string
		InputSchema struct {
			AdditionalProperties bool
			Properties           object
		}
		OutputSchema struct {
			AdditionalProperties bool
			Required             []string
			Properties           map[string]struct {
				Maximum int
				Const   string
			}
		}
	}
	if json.Unmarshal(tool, &spec) != nil || spec.Name != bridge.ToolName ||
		spec.InputSchema.AdditionalProperties || len(spec.InputSchema.Properties) != 0 ||
		spec.OutputSchema.AdditionalProperties || len(spec.OutputSchema.Properties) != 7 ||
		len(spec.OutputSchema.Required) != 7 || spec.OutputSchema.Properties["schema"].Const != "sukashi.summary.v1" {
		t.Fatal("tool contract")
	}
	for _, k := range []string{"context", "review", "suspicious", "issues", "omitted"} {
		if spec.OutputSchema.Properties[k].Maximum != report.MaxObserved {
			t.Fatal("summary bounds")
		}
	}
	v, err := os.ReadFile("../../VERSION")
	if err != nil || strings.TrimSpace(string(v)) != identity["version"] {
		t.Fatal("version mismatch")
	}
}

func TestHandshakeStateTable(t *testing.T) {
	init := object{"protocolVersion": legacy, "capabilities": object{}, "clientInfo": object{"name": "demo", "version": "1"}}
	meta := object{versionKey: modern, capsKey: object{}}
	events := []struct {
		method string
		params object
		notice bool
		codes  [3]int
	}{
		{"initialize", init, false, [3]int{0, -32600, -32600}},
		{"initialize", object{}, false, [3]int{-32602, -32600, -32600}},
		{"notifications/initialized", object{}, true, [3]int{}},
		{"notifications/initialized", object{"extra": true}, true, [3]int{}},
		{"notifications/initialized", object{}, false, [3]int{-32601, -32601, -32601}},
		{"notifications/other", object{}, true, [3]int{}},
		{"tools/list", object{}, false, [3]int{-32600, -32600, 0}},
		{"tools/call", object{"name": bridge.ToolName, "arguments": object{}}, false, [3]int{-32600, -32600, 0}},
		{"tools/call", object{"name": bridge.ToolName, "arguments": object{"path": "sample"}}, false, [3]int{-32600, -32600, -32602}},
		{"ping", object{}, false, [3]int{}},
		{"server/discover", object{"_meta": meta}, false, [3]int{}},
		{"tools/list", object{"_meta": meta}, false, [3]int{}},
		{"tools/call", object{"_meta": meta, "name": bridge.ToolName}, false, [3]int{}},
		{"tools/call", object{"_meta": meta, "name": bridge.ToolName, "extra": true}, false, [3]int{-32602, -32602, -32602}},
		{"resources/list", object{}, false, [3]int{-32601, -32601, -32601}},
	}
	for _, start := range []phase{newSession, awaitingReady, ready} {
		for i, event := range events {
			s := session{phase: start}
			params := object{}
			for k, v := range event.params {
				params[k] = v
			}
			req := object{"jsonrpc": "2.0", "method": event.method, "params": params}
			if !event.notice {
				req["id"] = json.Number("4")
			}
			resp := s.handle(req, map[uint64]bool{})
			if (resp == nil) != event.notice {
				t.Fatalf("event %d unexpected notification behavior", i)
			}
			code := 0
			if resp != nil && resp.Error != nil {
				code = resp.Error.Code
			}
			if code != event.codes[start] {
				t.Fatalf("event %d phase %d code %d", i, start, code)
			}
			want := start
			if i == 0 && start == newSession {
				want = awaitingReady
			}
			if i == 2 && start == awaitingReady {
				want = ready
			}
			if s.phase != want {
				t.Fatalf("event %d wrong transition", i)
			}
		}
	}
	t.Logf("phases=3 events=%d transitions=%d", len(events), 3*len(events))
}

type ioFault struct{ short bool }

func (ioFault) Read([]byte) (int, error) { return 0, errors.New("NOTE") }
func (f ioFault) Write(p []byte) (int, error) {
	if f.short {
		return len(p) - 1, nil
	}
	return 0, errors.New("NOTE")
}

func TestTransportLimits(t *testing.T) {
	ping := "{\"jsonrpc\":\"2.0\",\"method\":\"ping\",\"id\":0}\n"
	notif := "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/other\"}\n"
	good := report.Failure("internal")
	exact := strings.Repeat(" ", maxFrame-len(ping)) + ping
	for _, tc := range []struct {
		input  io.Reader
		output io.Writer
		code   int
	}{
		{strings.NewReader(""), io.Discard, 0},
		{strings.NewReader(exact), io.Discard, 0},
		{strings.NewReader(" " + exact), io.Discard, 2},
		{bufio.NewReaderSize(strings.NewReader(" "+exact), 2*maxFrame), io.Discard, 2},
		{strings.NewReader(strings.Repeat(notif, maxFrames)), io.Discard, 0},
		{strings.NewReader(strings.Repeat(notif, maxFrames+1)), io.Discard, 2},
		{strings.NewReader(strings.TrimSpace(ping)), io.Discard, 2},
		{ioFault{}, io.Discard, 2},
		{strings.NewReader(ping), ioFault{}, 2},
		{strings.NewReader(ping), ioFault{true}, 2},
		{strings.NewReader("bad\n"), ioFault{true}, 2},
	} {
		if code := Serve(tc.input, tc.output, good); code != tc.code {
			t.Fatalf("transport %d", code)
		}
	}
	if writeReply(io.Discard, reply{Result: strings.Repeat("a", maxReply)}) {
		t.Fatal("oversized response")
	}
}

func TestClosedFrames(t *testing.T) {
	for _, tc := range []struct {
		line  string
		fault *fault
	}{
		{"{", parseError}, {"{}{}", parseError}, {"\xff", parseError}, {"null", badRequest}, {"[]", badRequest},
		{`{"k":1,"\u006b":2}`, badRequest},
		{`{"a":[{"k":true,"k":false}]}`, badRequest},
		{strings.Repeat(`{"a":`, maxDepth) + "1" + strings.Repeat("}", maxDepth), nil},
		{strings.Repeat(`{"a":`, maxDepth+1) + "1" + strings.Repeat("}", maxDepth+1), badRequest},
	} {
		if _, e := parse([]byte(tc.line)); e != tc.fault {
			t.Fatal("frame classification")
		}
	}
}

func TestNeverTrustBadScannerValue(t *testing.T) {
	r := report.Failure("FREE_NOTE")
	q := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"_meta":{"%s":"%s","%s":{}},"name":"%s"}}`, versionKey, modern, capsKey, bridge.ToolName)
	var b bytes.Buffer
	if Serve(strings.NewReader(q+"\n"), &b, r) != 0 || bytes.Contains(b.Bytes(), []byte("FREE_NOTE")) ||
		!bytes.Contains(b.Bytes(), []byte(`"isError":true`)) || !bytes.Contains(b.Bytes(), []byte(`"status":"incomplete"`)) {
		t.Fatal("untrusted report")
	}
}
