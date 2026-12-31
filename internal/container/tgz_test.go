package container

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"strings"
	"testing"
)

type tgzEntry struct {
	name string
	kind byte
	text string
}

func tarFixture(t *testing.T, format tar.Format, entries ...tgzEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, e := range entries {
		h := tar.Header{Name: e.name, Mode: 0644, Typeflag: e.kind, Size: int64(len(e.text)), Format: format}
		if e.kind == tar.TypeSymlink || e.kind == tar.TypeLink {
			h.Linkname = "notes.txt"
		}
		if format == tar.FormatPAX {
			h.PAXRecords = map[string]string{"comment": "sample"}
		}
		if err := w.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(e.text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func gzipFixture(t *testing.T, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTGZMembers(t *testing.T) {
	entries := []tgzEntry{
		{"package/", tar.TypeDir, ""},
		{"package/package.json", tar.TypeReg, "{}"},
		{"package/" + strings.Repeat("a", 92) + "/notes.txt", tar.TypeReg, "日本語"},
		{"package/empty.txt", tar.TypeReg, ""},
		{"package/line.txt", tar.TypeReg, strings.Repeat("a", 512)},
	}
	raw := gzipFixture(t, tarFixture(t, tar.FormatUSTAR, entries...))
	var budget Budget
	var count int
	p := TGZ(raw, &budget, func(name string, dir bool, data []byte) Problem {
		if count == len(entries) {
			t.Fatal("unexpected member")
		}
		want := entries[count]
		if name != want.name || dir != (want.kind == tar.TypeDir) || string(data) != want.text {
			t.Fatalf("member %d differs", count)
		}
		count++
		return OK
	})
	if p != OK || count != len(entries) || budget != (Budget{Members: 5, Bytes: 523}) {
		t.Fatalf("problem=%q visits=%d budget=%+v", p, count, budget)
	}
}

func TestTGZBudgetAndVisitor(t *testing.T) {
	raw := gzipFixture(t, tarFixture(t, tar.FormatUSTAR, tgzEntry{"a.txt", tar.TypeReg, "ab"}, tgzEntry{"b.txt", tar.TypeReg, "c"}))
	for _, tc := range []struct {
		name          string
		before, after Budget
		visit, want   Problem
	}{
		{"count", Budget{Members: MaxMembers - 1}, Budget{Members: MaxMembers, Bytes: 2}, OK, Limit},
		{"bytes", Budget{Bytes: MaxBytes - 2}, Budget{Members: 1, Bytes: MaxBytes}, OK, Limit},
		{"visitor", Budget{}, Budget{Members: 1, Bytes: 2}, BadPath, BadPath},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			b := tc.before
			p := TGZ(raw, &b, func(string, bool, []byte) Problem { n++; return tc.visit })
			if p != tc.want || n != 1 || b != tc.after {
				t.Fatalf("problem=%q visits=%d budget=%+v", p, n, b)
			}
		})
	}
}

func TestTGZIntegrity(t *testing.T) {
	plain := tarFixture(t, tar.FormatUSTAR, tgzEntry{"notes.txt", tar.TypeReg, "abc"})
	raw := gzipFixture(t, plain)
	badCRC := bytes.Clone(raw)
	badCRC[len(raw)-8]++
	badSize := bytes.Clone(raw)
	badSize[len(raw)-4]++
	badHeader := bytes.Clone(plain)
	badHeader[0]++
	badPad := bytes.Clone(plain)
	badPad[515]++
	for _, tc := range []struct {
		name string
		raw  []byte
		want Problem
	}{
		{"ok", raw, OK},
		{"empty tar", gzipFixture(t, tarFixture(t, tar.FormatUSTAR)), OK},
		{"short gzip", raw[:3], Malformed},
		{"short trailer", raw[:len(raw)-1], Malformed},
		{"gzip crc", badCRC, Malformed},
		{"gzip size", badSize, Malformed},
		{"extra byte", append(bytes.Clone(raw), 0), Malformed},
		{"second stream", append(bytes.Clone(raw), raw...), Malformed},
		{"short header", gzipFixture(t, plain[:510]), Malformed},
		{"header sum", gzipFixture(t, badHeader), Malformed},
		{"short member", gzipFixture(t, plain[:514]), Malformed},
		{"short padding", gzipFixture(t, plain[:600]), Malformed},
		{"padding", gzipFixture(t, badPad), Malformed},
		{"one end block", gzipFixture(t, plain[:len(plain)-512]), Malformed},
		{"short end block", gzipFixture(t, plain[:len(plain)-1]), Malformed},
		{"extra record padding", gzipFixture(t, append(bytes.Clone(plain), make([]byte, 19*512)...)), OK},
		{"too much record padding", gzipFixture(t, append(bytes.Clone(plain), make([]byte, 20*512)...)), Limit},
		{"partial record", gzipFixture(t, append(bytes.Clone(plain), 0)), Malformed},
		{"nonzero tail", gzipFixture(t, append(bytes.Clone(plain), 1)), Malformed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := TGZ(tc.raw, &Budget{}, func(string, bool, []byte) Problem { return OK })
			if p != tc.want {
				t.Fatalf("problem=%q want %q", p, tc.want)
			}
		})
	}
}

func TestTGZOtherHeaders(t *testing.T) {
	for _, tc := range []struct {
		name   string
		format tar.Format
		kind   byte
		want   Problem
	}{
		{"GNU", tar.FormatGNU, tar.TypeReg, Unsupported},
		{"PAX", tar.FormatPAX, tar.TypeReg, Unsupported},
		{"symlink", tar.FormatUSTAR, tar.TypeSymlink, Special},
		{"link", tar.FormatUSTAR, tar.TypeLink, Special},
		{"FIFO", tar.FormatUSTAR, tar.TypeFifo, Special},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := gzipFixture(t, tarFixture(t, tc.format, tgzEntry{"notes.txt", tc.kind, ""}))
			p := TGZ(raw, &Budget{}, func(string, bool, []byte) Problem {
				t.Fatal("visited unsupported member")
				return OK
			})
			if p != tc.want {
				t.Fatalf("problem=%q want %q", p, tc.want)
			}
		})
	}
}

func TestTGZHeaderFields(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset int
		field  string
		want   Problem
		budget Budget
	}{
		{"portable owner IDs", 108, strings.Repeat("\x00", 16), OK, Budget{Members: 1, Bytes: 2}},
		{"special mode", 100, "0004644\x00", Special, Budget{}},
		{"octal size", 124, "00000000008\x00", Malformed, Budget{}},
		{"unterminated size", 124, "000000000002", Malformed, Budget{}},
		{"directory with size", 156, "5", Malformed, Budget{}},
		{"device number", 329, "0000001\x00", Special, Budget{}},
		{"version", 263, "01", Unsupported, Budget{}},
		{"extension", 156, "S", Unsupported, Budget{}},
		{"declared over limit", 124, fmt.Sprintf("%011o\x00", MaxFile+1), Limit, Budget{}},
		{"truncated data", 124, "00000004001\x00", Malformed, Budget{Members: 1, Bytes: 2049}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plain := tarFixture(t, tar.FormatUSTAR, tgzEntry{"package/package.json", tar.TypeReg, "{}"})
			copy(plain[tc.offset:], tc.field)
			copy(plain[148:156], "        ")
			var sum int
			for _, v := range plain[:512] {
				sum += int(v)
			}
			copy(plain[148:156], fmt.Sprintf("%06o \x00", sum))
			var b Budget
			n := 0
			p := TGZ(gzipFixture(t, plain), &b, func(name string, dir bool, data []byte) Problem {
				n++
				if name != "package/package.json" || dir || string(data) != "{}" {
					t.Fatal("wrong member")
				}
				return OK
			})
			wantVisits := 0
			if tc.want == OK {
				wantVisits = 1
			}
			if p != tc.want || b != tc.budget || n != wantVisits {
				t.Fatalf("problem=%q visits=%d budget=%+v", p, n, b)
			}
		})
	}
}
