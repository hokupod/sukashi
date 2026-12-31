package ucd

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func rows(t *testing.T, file string, visit func(key, prop string)) {
	t.Helper()
	f, e := os.Open("../../ucd/" + file)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		row := strings.Split(strings.Split(s.Text(), "#")[0], ";")
		if len(row) >= 2 {
			visit(strings.TrimSpace(row[0]), strings.TrimSpace(row[1]))
		}
	}
	if s.Err() != nil {
		t.Fatal(s.Err())
	}
}
func num(t *testing.T, s string) rune {
	t.Helper()
	i, e := strconv.ParseInt(s, 16, 32)
	if e != nil {
		t.Fatal(e)
	}
	return rune(i)
}

// Independent slow oracle over every Unicode code position, including gaps.
func TestAllCodePositions(t *testing.T) {
	masks := map[string]Flags{"Default_Ignorable_Code_Point": Ignorable, "Bidi_Control": Bidi, "Join_Control": Join, "Variation_Selector": Selector, "Noncharacter_Code_Point": Noncharacter, "Cf": Format, "Cc": Control, "Co": Private, "Zs": Space, "Zl": LineSep, "Zp": LineSep}
	want := make([]Flags, utf8.MaxRune+1)
	for _, f := range []string{"DerivedCoreProperties.txt", "PropList.txt", "extracted/DerivedGeneralCategory.txt"} {
		rows(t, "18.0.0/ucd/"+f, func(key, p string) {
			mask, ok := masks[p]
			if !ok {
				return
			}
			ends := strings.Split(key, "..")
			for j, end := num(t, ends[0]), num(t, ends[len(ends)-1]); j <= end; j++ {
				want[j] |= mask
			}
		})
	}
	counts := map[Flags]int{}
	for i, mask := range want {
		if got := Properties(rune(i)); got != mask {
			t.Fatalf("U+%04X: got %d want %d", i, got, mask)
		}
		for f := Flags(1); f <= LineSep; f <<= 1 {
			if mask&f != 0 {
				counts[f]++
			}
		}
	}
	for flag, count := range map[Flags]int{Bidi: 12, Private: 137468, Selector: 260, Noncharacter: 66, Control: 65, Join: 2} {
		if counts[flag] != count {
			t.Fatalf("mask %d unexpected count %d", flag, counts[flag])
		}
	}
	t.Logf("positions=%d spans=%d default_ignorable=%d format=%d", len(want), len(ranges), counts[Ignorable], counts[Format])
	if Properties(-1) != 0 || Properties(0x110000) != 0 {
		t.Fatal("out of range")
	}
}
func TestRegisteredPairs(t *testing.T) {
	unique := map[[2]rune]bool{}
	for _, p := range []string{"18.0.0/ucd/StandardizedVariants.txt", "18.0.0/ucd/emoji/emoji-variation-sequences.txt", "IVD_Sequences-2026-08-03.txt"} {
		rows(t, p, func(key, _ string) {
			xy := strings.Fields(key)
			a, b := num(t, xy[0]), num(t, xy[1])
			if len(xy) != 2 || !RegisteredPair(a, b) || Properties(b)&Selector == 0 {
				t.Fatal("missing pair")
			}
			unique[[2]rune{a, b}] = true
		})
	}
	if len(unique) != len(pairs) || RegisteredPair(-1, 0xfe0f) || RegisteredPair('A', 0xe0100) || RegisteredPair(0x845b, -1) {
		t.Fatal("incorrect pair coverage")
	}
	for i := 1; i < len(pairs); i++ {
		if pairs[i-1] >= pairs[i] {
			t.Fatal("unordered pairs")
		}
	}
	t.Logf("distinct registered pairs=%d", len(pairs))
}
func TestEmojiSequences(t *testing.T) {
	n := 0
	for _, p := range []string{"emoji-sequences.txt", "emoji-zwj-sequences.txt"} {
		rows(t, "18.0.0/emoji/"+p, func(key, prop string) {
			if !strings.Contains(key, " ") {
				return
			}
			var seq []rune
			for _, v := range strings.Fields(key) {
				seq = append(seq, num(t, v))
			}
			contains := false
			for _, r := range seq {
				if Properties(r)&(Ignorable|Format) != 0 {
					contains = true
				}
			}
			if !contains {
				return
			}
			n++
			s := string(seq)
			if EmojiPrefix([]byte(s+"!")) != len(s) {
				t.Fatalf("unexpected prefix length in %s", prop)
			}
		})
	}
	if n < 1600 || EmojiPrefix([]byte("abc")) != 0 || EmojiPrefix(nil) != 0 {
		t.Fatal("coverage")
	}
	t.Logf("emoji sequences with ignorable or format=%d trie nodes=%d", n, len(nodes))
}
