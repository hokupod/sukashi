package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOfflineReproduction(t *testing.T) {
	read := func(p string) ([]byte, error) { return os.ReadFile(filepath.Join("../..", p)) }
	got, err := build(read)
	if err != nil {
		t.Fatal(err)
	}
	want, err := read("internal/ucd/tables_gen.go")
	if err != nil || !bytes.Equal(got, want) {
		t.Fatal("generated table drift")
	}
}
func TestRejectUnpinnedInputs(t *testing.T) {
	if _, err := build(func(string) ([]byte, error) { return []byte("invalid"), nil }); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatal(err)
	}
	bad := errors.New("read failed")
	if _, err := build(func(string) ([]byte, error) { return nil, bad }); !errors.Is(err, bad) {
		t.Fatal(err)
	}
}
func TestMalformed(t *testing.T) {
	d := data{nodes: []trie{{}}, pairs: map[uint64]bool{}}
	for _, bad := range []string{"ff..00", "D800", "110000", "NaN", "D7FF..E000", "1..", "1..2..3"} {
		if d.addProperty(bad, 1) == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	for _, bad := range []string{"01", "01 02 03", "01 XX"} {
		if d.addSequence(bad, true) == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{"\xff", "missing delimiter", "1;untrusted"} {
		if d.parse("unknown", []byte(bad)) == nil {
			t.Fatal("unexpected data accepted")
		}
	}
}
