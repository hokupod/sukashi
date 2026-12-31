package policy

import (
	"bufio"
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/hokupod/sukashi/report"
)

func inspect(t *testing.T, scope string, b []byte) report.Report {
	t.Helper()
	out := report.New()
	out.Entries = 1
	ok := Inspect(&out, 1, scope, b)
	if ok || scope == report.Name {
		out.Files = 1
	}
	out.Finish()
	wire, e := report.Encode(out)
	if e != nil {
		t.Fatalf("invalid contract: %+v", out)
	}
	if _, e := report.Check(wire, out.Exit()); e != nil {
		t.Fatal(e)
	}
	return out
}
func TestOrdinaryText(t *testing.T) {
	for _, s := range []string{"", "hello\n", "\t日本語のコメント\r\n", "か\u3099", "cafe\u0301", "مرحبا", "עברית", "\U0001F600", "\ufffd", "123 # *"} {
		if r := inspect(t, report.Content, []byte(s)); r.Status != report.Clean {
			t.Fatalf("unexpected finding: %+v", r)
		}
	}
}
func TestClasses(t *testing.T) {
	cases := []struct {
		name, text, kind, level string
		n                       int
	}{
		{"leading BOM", "\ufeffx", "bom", "context", 1},
		{"interior BOM", "x\ufeff", "bom", "review", 1},
		{"zero width space", "\u200b", "default_ignorable", "review", 1},
		{"soft hyphen", "a\u00adb", "default_ignorable", "review", 1},
		{"grapheme joiner", "\u034f", "default_ignorable", "review", 1},
		{"hangul filler", "\u3164", "default_ignorable", "review", 1},
		{"braille blank", "\u2800", "blank", "review", 1},
		{"format", "\u0600", "format", "review", 1},
		{"variation", "\ufe0f", "variation", "review", 1},
		{"supplementary variation", "\U000E0100", "variation", "review", 1},
		{"adjacent selectors", "\ufe0f\ufe0f", "variation", "suspicious", 2},
		{"adjacent default ignorable", "\u200b\u200b", "default_ignorable", "suspicious", 2},
		{"tag", "\U000e007f", "tag", "review", 1},
		{"bidi mark", "\u200f", "bidi", "suspicious", 1},
		{"bidi isolate", "\u2066", "bidi", "suspicious", 1},
		{"control", "\x01", "control", "suspicious", 1},
		{"lone CR", "a\rb", "control", "suspicious", 1},
		{"C1 control", "\u0085", "control", "suspicious", 1},
		{"DEL", "\u007f", "control", "suspicious", 1},
		{"separator", "\u2028", "separator", "suspicious", 1},
		{"noncharacter", "\ufdd0", "noncharacter", "suspicious", 1},
		{"private BMP", "\ue000", "private_use", "review", 1},
		{"private supplemental A", "\U000ffffd", "private_use", "review", 1},
		{"private supplemental B", "\U0010fffd", "private_use", "review", 1},
		{"two private", "\ue000\ue000", "private_use", "suspicious", 2},
		{"no break space", "\u00a0", "space", "review", 1},
		{"ideographic space", "日\u3000本", "space", "context", 1},
		{"registered Japanese IVS", "\u845b\U000e0100", "variation", "context", 1},
		{"unregistered base", "a\U000e0100", "variation", "review", 1},
		{"emoji display", "\u2764\ufe0f", "variation", "context", 1},
		{"text display", "\u2764\ufe0e", "variation", "context", 1},
		{"emoji joiner", "\U0001f469\u200d\U0001f4bb", "join_control", "context", 1},
		{"standalone joiner", "\u200d", "join_control", "review", 1},
		{"orthographic joiner", "می\u200cروم", "join_control", "review", 1},
		{"invalid UTF8", "\xff", "invalid_utf8", "incomplete", 1},
		{"truncated UTF8", "\xe3\x81", "invalid_utf8", "incomplete", 2},
		{"binary indicator", "a\x00", "nul_or_binary", "incomplete", 1},
		{"UTF16 LE", "\xff\xfea\x00", "unsupported_encoding", "incomplete", 1},
		{"UTF16 BE", "\xfe\xff\x00a", "unsupported_encoding", "incomplete", 1},
		{"UTF32 BE", "\x00\x00\xfe\xff", "unsupported_encoding", "incomplete", 1},
		{"UTF32 LE", "\xff\xfe\x00\x00", "unsupported_encoding", "incomplete", 1},
		{"archive signature only", "PK\x03\x04", "unsupported_format", "incomplete", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := inspect(t, report.Content, []byte(c.text))
			if len(r.Records) != 1 || r.Records[0].Kind != c.kind || r.Records[0].Level != c.level || r.Records[0].Count != c.n {
				t.Fatalf("got %+v", r)
			}
			if (r.Status == report.Incomplete) != (c.level == report.Incomplete) {
				t.Fatal("wrong status")
			}
		})
	}
}
func TestNames(t *testing.T) {
	for _, name := range []string{"\n", "\r", "\t"} {
		got := inspect(t, report.Name, []byte(name))
		if got.Suspicious != 1 {
			t.Fatal("filename controls")
		}
	}
	if r := inspect(t, report.Name, []byte("\ufeff")); r.Review != 1 {
		t.Fatal("filename is not content")
	}
	if r := inspect(t, report.Name, []byte("\xff")); r.Status != report.Incomplete {
		t.Fatal("invalid name")
	}
}
func TestPositionsAndPartial(t *testing.T) {
	r := inspect(t, report.Content, []byte("a\r\n日\t\u200b \u200b\xff\u200f"))
	if r.Files != 0 || r.Status != report.Incomplete || r.Issues != 1 || r.Suspicious != 1 || r.Review != 2 || len(r.Records) != 3 {
		t.Fatalf("%+v", r)
	}
	first := r.Records[0]
	if first.Line != 2 || first.Column != 3 || first.Offset != 7 || first.Count != 2 {
		t.Fatal(first)
	}
}
func TestCoalescing(t *testing.T) {
	r := inspect(t, report.Content, bytes.Repeat([]byte("a\u3000"), 256))
	if r.Context != 256 || len(r.Records) != 1 || r.Records[0].Count != 256 {
		t.Fatal("coalescing")
	}
}
func TestAllListedContexts(t *testing.T) {
	for _, name := range []string{"18.0.0/emoji/emoji-zwj-sequences.txt", "18.0.0/emoji/emoji-sequences.txt", "18.0.0/ucd/emoji/emoji-variation-sequences.txt", "18.0.0/ucd/StandardizedVariants.txt", "IVD_Sequences-2026-08-03.txt"} {
		f, e := os.Open("../../ucd/" + name)
		if e != nil {
			t.Fatal(e)
		}
		s := bufio.NewScanner(f)
		for s.Scan() {
			fields := strings.Split(strings.Split(s.Text(), "#")[0], ";")
			if len(fields) < 2 {
				continue
			}
			nums := strings.Fields(fields[0])
			if len(nums) < 2 {
				continue
			}
			var input []rune
			for _, tok := range nums {
				v, e := strconv.ParseInt(tok, 16, 32)
				if e != nil {
					t.Fatal(e)
				}
				input = append(input, rune(v))
			}
			r := report.Report{}
			ok := Inspect(&r, 1, report.Content, []byte(string(input)))
			if !ok || r.Review+r.Suspicious+r.Issues > 0 {
				t.Fatalf("unexpected signal on %s %v %+v", name, nums, r)
			}
			if !strings.HasPrefix(strings.TrimSpace(fields[1]), "RGI_Emoji_Flag") && !strings.HasPrefix(strings.TrimSpace(fields[1]), "RGI_Emoji_Modifier") && r.Context == 0 {
				t.Fatalf("missed listed context in %s %v", name, nums)
			}
		}
		if s.Err() != nil {
			t.Fatal(s.Err())
		}
		f.Close()
	}
}

func TestTarHeaderAndOrdinaryWord(t *testing.T) {
	prefix := strings.Repeat("a", 257)
	if r := inspect(t, report.Content, []byte(prefix+"ustar\x00")); r.Records[0].Kind != "unsupported_format" {
		t.Fatal("signature")
	}
	if r := inspect(t, report.Content, []byte(prefix+"ustard")); r.Status != report.Clean {
		t.Fatal("word")
	}
}
