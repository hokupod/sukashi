package main

import (
	"bytes"
	"testing"

	"github.com/hokupod/sukashi/packagewire"
	"github.com/hokupod/sukashi/report"
)

func TestGate(t *testing.T) {
	clean := report.New()
	clean.Entries = 1
	clean.Files = 1
	clean.Finish()
	raw, _ := report.Encode(clean)
	bound := packagewire.Item{Format: "tgz", Problem: "none", Unicode: &clean, Bound: true}
	one, _ := packagewire.Encode(packagewire.New("npm", []packagewire.Item{bound}))
	two, _ := packagewire.Encode(packagewire.New("npm", []packagewire.Item{bound, bound}))
	for _, tc := range []struct {
		mode string
		raw  []byte
		ok   bool
	}{
		{"source", raw, true}, {"source", one, false}, {"npm", one, true}, {"npm", raw, false}, {"uv", one, false}, {"inspect", one, false}, {"npm", two, false},
		{"source", nil, false}, {"source", append(bytes.Clone(raw), ' '), false}, {"source", bytes.Repeat([]byte{' '}, report.MaxJSON+1), false},
	} {
		if accept(tc.mode, bytes.NewReader(tc.raw)) != tc.ok {
			t.Fatal("action accepted wrong capture")
		}
	}
}
