// Package mcp serves one immutable, validated summary over bounded stdio.
// It accepts no filesystem capability, path resolver or process launcher.
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"unicode/utf8"

	"github.com/hokupod/sukashi/bridge"
	"github.com/hokupod/sukashi/report"
)

const (
	maxFrame  = 8192
	maxFrames = 64
	maxReply  = 2048
	maxDepth  = 16
)

type object = map[string]any

// Token parsing retains exact key spelling and catches duplicates at every
// depth, including equivalent escaped spellings. Array contents are unused.
func readValue(d *json.Decoder, depth int) (any, bool) {
	v, err := d.Token()
	if err != nil {
		return nil, false
	}
	delim, compound := v.(json.Delim)
	if !compound {
		return v, true
	}
	if depth >= maxDepth {
		return nil, false
	}
	switch delim {
	case '{':
		obj := object{}
		for d.More() {
			key, err := d.Token()
			k, ok := key.(string)
			if err != nil || !ok {
				return nil, false
			}
			if _, duplicate := obj[k]; duplicate {
				return nil, false
			}
			value, ok := readValue(d, depth+1)
			if !ok {
				return nil, false
			}
			obj[k] = value
		}
		end, err := d.Token()
		return obj, err == nil && end == json.Delim('}')
	case '[':
		for d.More() {
			if _, ok := readValue(d, depth+1); !ok {
				return nil, false
			}
		}
		end, err := d.Token()
		return struct{}{}, err == nil && end == json.Delim(']')
	}
	return nil, false
}

func parse(line []byte) (object, *fault) {
	if !utf8.Valid(line) || !json.Valid(line) {
		return nil, parseError
	}
	d := json.NewDecoder(bytes.NewReader(line))
	d.UseNumber()
	v, ok := readValue(d, 0)
	obj, isObject := v.(object)
	if !ok || !isObject {
		return nil, badRequest
	}
	return obj, nil
}

// A trusted caller allocates numeric safe integers. Arbitrary string IDs
// would place caller-chosen text in the response even on error.
func requestID(v any) (*uint64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return nil, false
	}
	i, err := strconv.ParseUint(string(n), 10, 53)
	return &i, err == nil
}

func writeReply(out io.Writer, response reply) bool {
	data, err := json.Marshal(response)
	if err != nil || len(data)+1 > maxReply {
		return false
	}
	data = append(data, '\n')
	n, err := out.Write(data)
	return err == nil && n == len(data)
}

// Serve returns a transport status, independent of the scan status. A
// malformed frame never produces a partial success or an unbounded read.
func Serve(in io.Reader, out io.Writer, r report.Report) int {
	wire, err := report.Encode(r)
	session := session{result: bridge.Result(wire, r.Exit(), err == nil, false)}
	reader := bufio.NewReaderSize(in, maxFrame)
	seen := make(map[uint64]bool)
	for i := 0; ; i++ {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			return 0
		}
		if i == maxFrames || err != nil || len(line) > maxFrame {
			return 2
		}
		obj, fault := parse(line)
		if fault != nil {
			if !writeReply(out, reply{Version: "2.0", Error: fault}) {
				return 2
			}
			continue
		}
		response := session.handle(obj, seen)
		if response != nil && !writeReply(out, *response) {
			return 2
		}
	}
}
