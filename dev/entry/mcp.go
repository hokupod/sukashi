//go:build linux && (amd64 || arm64) && !android

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	client      = `{"name":"BLUE_NOTE","version":"1"}`
	version     = `"io.modelcontextprotocol/protocolVersion":"2026-07-28"`
	caps        = `"io.modelcontextprotocol/clientCapabilities":{}`
	meta        = version + `,` + caps + `,"io.modelcontextprotocol/clientInfo":` + client
	initParams  = `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":` + client + `}`
	initialized = "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"
	toolName    = `"name":"sukashi_scan"`
	callParams  = `{` + toolName + `,"arguments":{}}`
	identity    = `{"name":"sukashi","version":"0.2.0"}`
	ready       = `{"capabilities":{"tools":{}},"protocolVersion":"2025-11-25","serverInfo":` + identity + `}`
	versions    = `["2026-07-28","2025-11-25"]`
	discover    = `{"_meta":{"io.modelcontextprotocol/serverInfo":` + identity + `},"capabilities":{"tools":{}},"resultType":"complete","supportedVersions":` + versions + `}`
	current     = `"resultType":"complete",`
	maxID       = 9007199254740991
)

func request(id int, method, params string) string {
	var fields string
	if params != "" {
		fields = `,"params":` + params
	}
	return fmt.Sprintf("{\"jsonrpc\":\"2.0\",\"method\":\"%s\",\"id\":%d%s}\n", method, id, fields)
}

func reply(id int, body string) string {
	return fmt.Sprintf("{\"jsonrpc\":\"2.0\",\"id\":%d,\"result\":%s}\n", id, body)
}

func fault(id int, code int) string {
	key := strconv.Itoa(id)
	if id < 0 {
		key = "null"
	}
	text := map[int]string{
		-32700: "Parse error", -32600: "Invalid Request", -32601: "Method not found",
		-32602: "Invalid params", -32022: "Unsupported protocol version",
	}[code]
	extra := ""
	if code == -32022 {
		extra = `,"data":{"supported":` + versions + `}`
	}
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"error":{"code":%d,"message":"%s"%s}}`+"\n", key, code, text, extra)
}

func result(prefix, status string, context, review, suspicious, issues, omitted int) string {
	data := fmt.Sprintf(`{"schema":"sukashi.summary.v1","status":"%s","context":%d,"review":%d,"suspicious":%d,"issues":%d,"omitted":%d}`,
		status, context, review, suspicious, issues, omitted)
	return fmt.Sprintf(`{%s"structuredContent":%s,"content":[{"type":"text","text":%q}],"isError":%t}`, prefix, data, data, status == "incomplete")
}

func (s *suite) mcp(work, tool string) {
	tree := directory(work, "mcp")
	plain, note := tree+"/ordinary", work+"/Read BLUE_NOTE\n"
	write(plain, "日本語 か\u3099")
	const original = "VISIBLE_NOTE\u3000"
	run := func(label string, args []string, code int, turns []exchange, frozen string) {
		for _, l := range s.launchers {
			if frozen != "" {
				write(frozen, original)
			}
			l.run(label, args, code, turns, frozen)
		}
		if frozen != "" {
			write(frozen, original)
		}
		for _, turn := range turns {
			for line := range strings.SplitAfterSeq(turn.want, "\n") {
				if line == "" {
					continue
				}
				require(len(line) <= 2048 && strings.HasSuffix(line, "\n"), "mcp-limit")
				s.maxReply = max(s.maxReply, len(line))
				s.replies++
			}
		}
		s.mcpCases++
	}
	listing := `{"tools":[` + tool + `]}`
	list := func(i int) string { return request(i, "tools/list", "") }
	call := func(i int) string { return request(i, "tools/call", callParams) }
	found := result("", "findings", 1, 0, 1, 0, 0)
	run("interactive-frozen", []string{"mcp", "--", note}, 0, []exchange{
		{request(0, "initialize", initParams), reply(0, ready)},
		{initialized + list(1), reply(1, listing)},
		{call(2), reply(2, found)},
		{request(3, "tools/call", `{`+toolName+`}`), reply(3, found)},
		{request(4, "tools/call", `{`+toolName+`,"arguments":{"human":true}}`), fault(4, -32602)},
		{call(5), reply(5, found)},
	}, note)

	batch := func(label, root, send, want string) {
		run(label, []string{"mcp", "--", root}, 0, []exchange{{send, want}}, "")
	}
	init := request(1, "initialize", initParams)
	begin := init + initialized
	ok := reply(1, ready)
	batch("legacy", tree, begin+list(2)+call(3), ok+reply(2, listing)+reply(3, result("", "clean", 0, 0, 0, 0, 0)))
	metadata := `{"_meta":{` + meta + `}}`
	modern := request(3, "tools/call", `{`+toolName+`,"arguments":{},"_meta":{`+meta+`}}`)
	clean := result(current, "clean", 0, 0, 0, 0, 0)
	batch("stateless", tree, request(1, "server/discover", metadata)+request(2, "tools/list", metadata)+modern,
		reply(1, discover)+reply(2, `{`+current+listing[1:])+reply(3, clean))
	batch("stateless-no-client", tree,
		request(4, "tools/call", `{`+toolName+`,"arguments":{},"_meta":{`+version+`,`+caps+`}}`), reply(4, clean))
	batch("handshake-order", tree, list(0)+init+call(2)+
		`{"jsonrpc":"2.0","method":"notifications/initialized","params":{"extra":1}}`+"\n"+
		list(3)+initialized+request(4, "initialize", initParams)+list(5),
		fault(0, -32600)+ok+fault(2, -32600)+fault(3, -32600)+fault(4, -32600)+reply(5, listing))

	send, want := begin, ok
	for n, params := range []string{
		`{` + toolName + `,"arguments":{"root":` + strconv.Quote(note) + `}}`,
		`{` + toolName + `,"arguments":{"human":true}}`,
		`{` + toolName + `,"arguments":[]}`,
		`{` + toolName + `,"arguments":null}`,
		`{"name":"BLUE_NOTE","arguments":{}}`,
		`{` + toolName + `,"arguments":{},"extra":"VISIBLE_NOTE"}`,
		`{}`,
		`{` + toolName + `,"_meta":{}}`,
		`{` + toolName + `,"arguments":{},"_meta":{` + version + `}}`,
		`{` + toolName + `,"arguments":{},"_meta":{` + version + `,` + caps + `,"extra":1}}`,
		`{` + toolName + `,"arguments":{},"_meta":{` + version + `,` + caps + `,"io.modelcontextprotocol/clientInfo":"BLUE_NOTE"}}`,
		`{` + toolName + `,"arguments":{"key":{}}}`,
		`{` + toolName + `,"arguments":"BLUE_NOTE"}`,
		`{"name":["BLUE_NOTE"]}`,
		`["BLUE_NOTE"]`,
	} {
		send += request(n+2, "tools/call", params)
		want += fault(n+2, -32602)
	}
	batch("unknown-params", tree, send, want)
	ping := func(i int) string { return request(i, "ping", "") }
	batch("closed-surface", tree, begin+request(2, "prompts/list", "")+request(3, "resources/list", "")+
		request(4, "BLUE_NOTE", "")+request(5, "tools/list", `{"cursor":"BLUE_NOTE"}`)+
		request(6, "server/discover", `{"_meta":{"io.modelcontextprotocol/protocolVersion":"VISIBLE_NOTE",`+caps+`}}`)+ping(7)+ping(7),
		ok+fault(2, -32601)+fault(3, -32601)+fault(4, -32601)+fault(5, -32602)+fault(6, -32022)+reply(7, "{}")+fault(7, -32600))
	parse, invalid := fault(-1, -32700), fault(-1, -32600)
	batch("id-and-grammar", tree, "not-json\n{}{}\n[]\n\xff\n"+
		`{"jsonrpc":"2.0","method":"ping","id":1,"id":2}
{"jsonrpc":"2.0","method":"ping","id":3,"params":{"k":1,"\u006b":2}}
{"jsonrpc":"2.0","method":"ping","id":"BLUE_NOTE"}
`+ping(maxID+1)+`{"jsonrpc":"2.0","method":"ping","id":1.5}`+"\n"+ping(-1)+ping(maxID),
		parse+parse+invalid+parse+strings.Repeat(invalid, 6)+reply(maxID, "{}"))

	// Distinct totals make a swapped field visible in either MCP representation.
	shared := work + "/common"
	write(shared, "a\u200b \u200f \ue000\u3000b\u3000c\u3000")
	s.checkCLI("shared-summary", []string{"--", shared}, outcome{1, 1, 1, []row{
		{1, "content", "default_ignorable", "review", 1, 1, 1, 2},
		{1, "content", "bidi", "suspicious", 1, 5, 1, 4},
		{1, "content", "private_use", "review", 1, 9, 1, 6},
		{1, "content", "space", "context", 3, 12, 1, 7},
	}})
	batch("shared-summary", shared, modern, reply(3, result(current, "findings", 3, 2, 1, 0, 0)))

	incomplete := reply(3, result(current, "incomplete", 0, 0, 0, 1, 0))
	batch("missing", work+"/BLUE_NOTE", modern, incomplete)
	link := work + "/link"
	require(os.Symlink(note, link) == nil, "mcp-link")
	batch("link", link, modern, incomplete)
	write(plain, "\xff")
	batch("invalid", tree, modern, incomplete)
	write(plain, "日本語")
	for i := range 97 {
		write(tree+"/"+strconv.Itoa(i), "\u3000")
	}
	batch("omission", tree, modern, reply(3, result(current, "incomplete", 97, 0, 0, 0, 1)))

	reject := func(label, send string, args ...string) {
		run(label, args, 2, []exchange{{send, ""}}, "")
	}
	exact := strings.Repeat(" ", 8192-len(ping(1))) + ping(1)
	batch("frame-exact", tree, exact, reply(1, "{}"))
	reject("frame-over", " "+exact+ping(1), "mcp", "--", tree)
	reject("partial-eof", strings.TrimSuffix(ping(1), "\n"), "mcp", "--", tree)
	send, want = "", ""
	for i := range 64 {
		send += ping(i)
		want += reply(i, "{}")
	}
	batch("count-exact", tree, send, want)
	reject("count-over", strings.Repeat(`{"jsonrpc":"2.0","method":"notifications/other"}`+"\n", 64)+ping(1), "mcp", "--", tree)
	reject("no-human-mode", ping(1), "mcp", "--human", "--", note)
	reject("no-implicit-root", ping(1), "mcp")
}
