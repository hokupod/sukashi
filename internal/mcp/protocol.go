package mcp

import (
	_ "embed"
	"encoding/json"
	"slices"

	"github.com/hokupod/sukashi/bridge"
)

const (
	legacy     = "2025-11-25"
	modern     = "2026-07-28"
	versionKey = "io.modelcontextprotocol/protocolVersion"
	capsKey    = "io.modelcontextprotocol/clientCapabilities"
	clientKey  = "io.modelcontextprotocol/clientInfo"
	infoKey    = "io.modelcontextprotocol/serverInfo"
)

//go:embed tool.json
var tool json.RawMessage

type phase uint8

const (
	newSession phase = iota
	awaitingReady
	ready
)

type session struct {
	phase  phase
	result bridge.ToolResult
}

type reply struct {
	Version string  `json:"jsonrpc"`
	ID      *uint64 `json:"id"`
	Result  any     `json:"result,omitempty"`
	Error   *fault  `json:"error,omitempty"`
}
type fault struct {
	Code    int       `json:"code"`
	Message string    `json:"message"`
	Data    *versions `json:"data,omitempty"`
}
type versions struct {
	Supported [2]string `json:"supported"`
}

var (
	supported    = versions{[2]string{modern, legacy}}
	parseError   = &fault{-32700, "Parse error", nil}
	badRequest   = &fault{-32600, "Invalid Request", nil}
	noMethod     = &fault{-32601, "Method not found", nil}
	badParams    = &fault{-32602, "Invalid params", nil}
	badVersion   = &fault{-32022, "Unsupported protocol version", &supported}
	identity     = object{"name": "sukashi", "version": "0.2.0"}
	capabilities = object{"tools": object{}}
)

func only(o object, keys ...string) bool {
	for field := range o {
		if !slices.Contains(keys, field) {
			return false
		}
	}
	return true
}

func nonempty(v any) bool {
	s, ok := v.(string)
	return ok && s != ""
}

func validClient(v any) bool {
	info, ok := v.(object)
	if !ok || !only(info, "name", "version", "title") || !nonempty(info["name"]) || !nonempty(info["version"]) {
		return false
	}
	title, present := info["title"]
	return !present || nonempty(title)
}

func (s *session) handle(request object, seen map[uint64]bool) *reply {
	method, _ := request["method"].(string)
	rawID, hasID := request["id"]
	valid := request["jsonrpc"] == "2.0" && method != "" && only(request, "jsonrpc", "id", "method", "params")
	params, hasParams := request["params"]
	args, objectParams := params.(object)
	if !hasID && method != "" {
		if valid && method == "notifications/initialized" && s.phase == awaitingReady &&
			(!hasParams || objectParams && len(args) == 0) {
			s.phase = ready
		}
		return nil
	}
	response := &reply{Version: "2.0", Error: badRequest}
	id, ok := requestID(rawID)
	if !ok {
		return response
	}
	response.ID = id
	if !valid || seen[*id] {
		return response
	}
	seen[*id] = true
	if hasParams && !objectParams {
		response.Error = badParams
		return response
	}
	response.Result, response.Error = s.dispatch(method, args)
	return response
}

// Modern messages supply their own metadata. They neither read nor change
// the legacy handshake, even on a stream carrying both supported profiles.
func (s *session) dispatch(method string, params object) (any, *fault) {
	meta, stateless := params["_meta"]
	if stateless {
		fields, ok := meta.(object)
		if !ok || !only(fields, versionKey, capsKey, clientKey) || !nonempty(fields[versionKey]) {
			return nil, badParams
		}
		if _, ok := fields[capsKey].(object); !ok {
			return nil, badParams
		}
		if info, ok := fields[clientKey]; ok && !validClient(info) {
			return nil, badParams
		}
		if fields[versionKey] != modern {
			return nil, badVersion
		}
		delete(params, "_meta")
	}
	switch method {
	case "initialize":
		if stateless || s.phase != newSession {
			return nil, badRequest
		}
		if _, ok := params["capabilities"].(object); !ok || !nonempty(params["protocolVersion"]) ||
			!validClient(params["clientInfo"]) || !only(params, "protocolVersion", "clientInfo", "capabilities") {
			return nil, badParams
		}
		s.phase = awaitingReady
		return object{"protocolVersion": legacy, "serverInfo": identity, "capabilities": capabilities}, nil
	case "server/discover":
		if !stateless || len(params) != 0 {
			return nil, badParams
		}
		return object{"resultType": "complete", "supportedVersions": supported.Supported, "capabilities": capabilities, "_meta": object{infoKey: identity}}, nil
	case "ping":
		if len(params) != 0 {
			return nil, badParams
		}
		if stateless {
			return object{"resultType": "complete"}, nil
		}
		return object{}, nil
	case "tools/list", "tools/call":
		if !stateless && s.phase != ready {
			return nil, badRequest
		}
	default:
		return nil, noMethod
	}
	if method == "tools/list" {
		if len(params) != 0 {
			return nil, badParams
		}
		body := object{"tools": []json.RawMessage{tool}}
		if stateless {
			body["resultType"] = "complete"
		}
		return body, nil
	}
	if params["name"] != bridge.ToolName || !only(params, "name", "arguments") {
		return nil, badParams
	}
	if raw, present := params["arguments"]; present {
		if args, ok := raw.(object); !ok || len(args) != 0 {
			return nil, badParams
		}
	}
	if stateless {
		return struct {
			Type string `json:"resultType"`
			bridge.ToolResult
		}{"complete", s.result}, nil
	}
	return s.result, nil
}
