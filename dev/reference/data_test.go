package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPinnedFile(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sample.txt")
	const valid = "2764 FE0F ; Basic_Emoji ; heart\n"
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(valid)))
	if _, err := pinned(path, digest); err == nil {
		t.Fatal("missing data accepted")
	}
	for _, text := range []string{valid, valid + " ", valid[1:], valid[:len(valid)-1] + "!"} {
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := pinned(path, digest)
		if text == valid {
			if err != nil || got != valid {
				t.Fatal("valid data rejected")
			}
		} else if err == nil {
			t.Fatal("changed data accepted")
		}
	}
	if err := os.WriteFile(path, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := pinned(link, digest); err == nil {
		t.Fatal("link accepted")
	}
	if _, err := pinned(dir, digest); err == nil {
		t.Fatal("directory accepted")
	}
}

func TestIsolated(t *testing.T) {
	props := map[string][]rune{
		"Cc": {0, 9, 10, 13}, "Cf": {0xFEFF, 0x200D, 0x200E}, "Zs": {32, 0x3000},
		"Bidi_Control": {0x200E}, "Join_Control": {0x200D},
		"Default_Ignorable_Code_Point": {0xFEFF, 0x200D, 0x200E, 0xE0100},
		"Variation_Selector":           {0xE0100},
	}
	got := classify(props)
	for r, want := range map[rune]point{
		0:       {64, "nul_or_binary\tincomplete", "excluded\texcluded"},
		9:       {64, "-\t-", "control\tsuspicious"},
		13:      {64, "control\tsuspicious", "control\tsuspicious"},
		'/':     {0, "-\t-", "excluded\texcluded"},
		32:      {256, "-\t-", "-\t-"},
		0x200D:  {37, "join_control\treview", "join_control\treview"},
		0x200E:  {35, "bidi\tsuspicious", "bidi\tsuspicious"},
		0x2800:  {0, "blank\treview", "blank\treview"},
		0x3000:  {256, "space\tcontext", "space\tcontext"},
		0xDFFF:  {0, "excluded\texcluded", "excluded\texcluded"},
		0xFEFF:  {33, "bom\tcontext", "bom\treview"},
		0xE0100: {9, "variation\treview", "variation\treview"},
	} {
		if got[r] != want {
			t.Fatalf("classification at %d", r)
		}
	}
}

func TestOfficialRows(t *testing.T) {
	db := newData()
	if err := db.parse(pairs, "3402 E0100; collection-1\n3402 E0100; collection-2\n"); err != nil {
		t.Fatal(err)
	}
	if err := db.parse(emoji, "231A..231B ; Basic_Emoji # sample\n2764 FE0F ; Basic_Emoji ; heart\n"); err != nil {
		t.Fatal(err)
	}
	if len(db.pairs) != 1 || len(db.emoji) != 1 || len(db.ordinary) != 2 {
		t.Fatal("sequence counts")
	}
	for _, bad := range []string{"231A..2319 ; Basic_Emoji", "110000 ; Basic_Emoji", "D800 ; Basic_Emoji", "002F ; Basic_Emoji", "231A ; other", "231A"} {
		if err := db.parse(emoji, bad); err == nil {
			t.Fatal("invalid example accepted")
		}
	}
}
