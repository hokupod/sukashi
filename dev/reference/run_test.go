package main

import (
	"testing"
)

func TestExactOutput(t *testing.T) {
	const expected = "ok\n"
	for i, parts := range [][]string{{"ok\n"}, {"o", "k\n"}, {"ok"}, {"OK\n"}, {"ok\n", "\n"}, {"ok\n!"}, nil} {
		w := exact{left: []byte(expected)}
		for _, part := range parts {
			if _, err := w.Write([]byte(part)); err != nil {
				break
			}
		}
		if w.complete() != (i < 2) {
			t.Fatalf("comparison %d", i)
		}
	}
	var stderr exact
	if !stderr.complete() {
		t.Fatal("empty stderr")
	}
	if _, err := stderr.Write([]byte("notice")); err == nil || stderr.complete() {
		t.Fatal("stderr accepted")
	}
}
