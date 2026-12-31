package container

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeZIP(t *testing.T, fixed bool, text string, entries ...zip.FileHeader) []byte {
	t.Helper()
	var dst bytes.Buffer
	w := zip.NewWriter(&dst)
	for _, h := range entries {
		var out io.Writer
		var err error
		data := []byte(text)
		if strings.HasSuffix(h.Name, "/") {
			data = nil
		}
		if fixed {
			h.CreatorVersion, h.ReaderVersion = 3<<8|20, 20
			h.ExternalAttrs = 0600 << 16
			h.CRC32 = crc32.ChecksumIEEE(data)
			h.UncompressedSize64 = uint64(len(data))
			if h.Method == zip.Deflate {
				var buf bytes.Buffer
				f, err := flate.NewWriter(&buf, flate.DefaultCompression)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.Write(data); err != nil {
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
				data = buf.Bytes()
			}
			h.CompressedSize64 = uint64(len(data))
			out, err = w.CreateRaw(&h)
		} else {
			out, err = w.CreateHeader(&h)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func TestZIPVisitsInOrder(t *testing.T) {
	dir := zip.FileHeader{Name: "docs/"}
	dir.SetMode(fs.ModeDir | 0755)
	text := "日本語\n"
	raw := writeZIP(t, false, text, dir,
		zip.FileHeader{Name: "docs/あ.txt", Method: zip.Deflate, Modified: time.Unix(1700000000, 0)},
		zip.FileHeader{Name: "note.txt", Method: zip.Store})
	type member struct {
		name string
		dir  bool
		text string
	}
	var got []member
	var budget Budget
	result := ZIP(raw, &budget, func(name string, directory bool, data []byte) Problem {
		got = append(got, member{name, directory, string(data)})
		return OK
	})
	want := []member{{"docs/", true, ""}, {"docs/あ.txt", false, text}, {"note.txt", false, text}}
	if result != OK || !slices.Equal(got, want) || budget != (Budget{Members: 3, Bytes: 2 * len(text)}) {
		t.Fatalf("ZIP result %q, %d visits, budget %+v", result, len(got), budget)
	}
}

func TestZIPFixedHeaders(t *testing.T) {
	for _, text := range []string{"", "sample\n"} {
		raw := writeZIP(t, true, text, zip.FileHeader{Name: "a.txt"}, zip.FileHeader{Name: "b.txt", Method: zip.Deflate})
		var names []string
		p := ZIP(raw, &Budget{}, func(name string, dir bool, body []byte) Problem {
			if dir || string(body) != text {
				t.Fatal("incorrect member")
			}
			names = append(names, name)
			return OK
		})
		if p != OK || !slices.Equal(names, []string{"a.txt", "b.txt"}) {
			t.Fatalf("ZIP result %q, %d visits", p, len(names))
		}
	}
}

func TestZIPStopsAtVisitor(t *testing.T) {
	raw := writeZIP(t, false, "a", zip.FileHeader{Name: "a.txt"}, zip.FileHeader{Name: "b.txt"})
	count := 0
	var budget Budget
	p := ZIP(raw, &budget, func(string, bool, []byte) Problem {
		count++
		return Duplicate
	})
	if p != Duplicate || count != 1 || budget != (Budget{Members: 1, Bytes: 1}) {
		t.Fatalf("ZIP result %q, %d visits, budget %+v", p, count, budget)
	}
}

func rejectZIP(t *testing.T, raw []byte, b *Budget, want Problem) {
	t.Helper()
	got := ZIP(raw, b, func(string, bool, []byte) Problem {
		t.Fatal("unexpected member")
		return OK
	})
	if got != want {
		t.Fatalf("ZIP result %q, want %q", got, want)
	}
}

func TestZIPUnsupportedEntries(t *testing.T) {
	for _, test := range []struct {
		label string
		h     zip.FileHeader
		want  Problem
	}{
		{"empty name", zip.FileHeader{}, BadPath},
		{"encrypted flag", zip.FileHeader{Name: "a", Flags: 1}, Unsupported},
		{"reserved flag", zip.FileHeader{Name: "a", Flags: 1 << 15}, Unsupported},
		{"comment", zip.FileHeader{Name: "a", Comment: "note"}, Unsupported},
		{"unknown extra", zip.FileHeader{Name: "a", Extra: []byte{2, 0, 0, 0}}, Unsupported},
		{"unmarked encoding", zip.FileHeader{Name: "字", NonUTF8: true}, Unsupported},
		{"invalid encoding", zip.FileHeader{Name: "\xff"}, Unsupported},
		{"directory bit on file", zip.FileHeader{Name: "a", ExternalAttrs: 0x10}, Special},
		{"file mode on directory", zip.FileHeader{Name: "a/", ExternalAttrs: 0100644 << 16}, Special},
		{"long name", zip.FileHeader{Name: strings.Repeat("a", MaxPath+1)}, Limit},
	} {
		t.Run(test.label, func(t *testing.T) {
			rejectZIP(t, writeZIP(t, false, "sample", test.h), &Budget{}, test.want)
		})
	}
	for _, mode := range []fs.FileMode{fs.ModeSymlink, fs.ModeNamedPipe, fs.ModeDevice, fs.ModeSocket, fs.ModeSetuid} {
		h := zip.FileHeader{Name: "a"}
		h.SetMode(mode)
		rejectZIP(t, writeZIP(t, false, "", h), &Budget{}, Special)
	}
}

func TestZIPIntegrity(t *testing.T) {
	raw := writeZIP(t, false, "sample", zip.FileHeader{Name: "a"})
	end := len(raw) - 22
	index := int(binary.LittleEndian.Uint32(raw[end+16:]))
	for _, test := range []struct {
		label string
		pos   int
		want  Problem
	}{
		{"local signature", 0, Malformed},
		{"local flags", 6, Malformed},
		{"local method", 8, Malformed},
		{"local name", 30, Malformed},
		{"content CRC", 31, Malformed},
		{"descriptor CRC", index - 12, Malformed},
		{"descriptor size", index - 4, Malformed},
		{"index signature", index, Malformed},
		{"unknown host", index + 5, Unsupported},
		{"unknown version", index + 6, Unsupported},
		{"unknown method", index + 10, Unsupported},
		{"stored size mismatch", index + 20, Malformed},
		{"missing extra", index + 30, Malformed},
		{"index disk", index + 34, Unsupported},
		{"local offset", index + 42, Malformed},
		{"multi disk", end + 4, Unsupported},
		{"member count", end + 8, Malformed},
		{"index size", end + 12, Malformed},
		{"index offset", end + 16, Malformed},
	} {
		t.Run(test.label, func(t *testing.T) {
			bad := bytes.Clone(raw)
			bad[test.pos] ^= 1
			rejectZIP(t, bad, &Budget{}, test.want)
		})
	}
	for i := range raw {
		rejectZIP(t, raw[:i], &Budget{}, Malformed)
	}
	rejectZIP(t, append(bytes.Clone(raw), 0), &Budget{}, Malformed)
	rejectZIP(t, writeZIP(t, false, ""), &Budget{}, Malformed)
}

func TestZIPUnsignedDescriptor(t *testing.T) {
	raw := writeZIP(t, false, "sample", zip.FileHeader{Name: "a", Method: zip.Deflate})
	index := int(binary.LittleEndian.Uint32(raw[len(raw)-6:]))
	raw = slices.Delete(raw, index-16, index-12)
	binary.LittleEndian.PutUint32(raw[len(raw)-6:], uint32(index-4))
	count := 0
	p := ZIP(raw, &Budget{}, func(name string, dir bool, data []byte) Problem {
		if name != "a" || dir || string(data) != "sample" {
			t.Fatal("incorrect member")
		}
		count++
		return OK
	})
	if p != OK || count != 1 {
		t.Fatalf("ZIP result %q, %d visits", p, count)
	}
}

func TestZIPFixedSizeAndCRC(t *testing.T) {
	raw := writeZIP(t, true, "sample", zip.FileHeader{Name: "a", Method: zip.Deflate})
	index := int(binary.LittleEndian.Uint32(raw[len(raw)-6:]))
	for _, test := range []struct {
		label string
		field int
		value uint32
		want  Problem
	}{
		{"CRC", 14, 0, Malformed},
		{"short size", 22, 5, Malformed},
		{"long size", 22, 7, Malformed},
		{"too large", 22, MaxFile + 1, Limit},
		{"ZIP64 size", 22, 0xffffffff, Unsupported},
		{"ZIP64 packed", 18, 0xffffffff, Unsupported},
		{"truncated", 18, uint32(index - 32), Malformed},
		{"missing bytes", 18, uint32(index - 30), Malformed},
	} {
		t.Run(test.label, func(t *testing.T) {
			bad := bytes.Clone(raw)
			binary.LittleEndian.PutUint32(bad[test.field:], test.value)
			binary.LittleEndian.PutUint32(bad[index+2+test.field:], test.value)
			rejectZIP(t, bad, &Budget{}, test.want)
		})
	}
}

func TestZIPUnaccountedBytes(t *testing.T) {
	raw := writeZIP(t, true, "ok", zip.FileHeader{Name: "a", Method: zip.Deflate})
	index := int(binary.LittleEndian.Uint32(raw[len(raw)-6:]))
	raw = slices.Insert(raw, index, 0)
	index++
	binary.LittleEndian.PutUint32(raw[len(raw)-6:], uint32(index))
	if p := ZIP(raw, &Budget{}, func(string, bool, []byte) Problem { return OK }); p != Malformed {
		t.Fatalf("ZIP result %q for trailing byte after member", p)
	}
	binary.LittleEndian.PutUint32(raw[18:], uint32(index-31))
	binary.LittleEndian.PutUint32(raw[index+20:], uint32(index-31))
	rejectZIP(t, raw, &Budget{}, Malformed)
}

func TestZIPBudget(t *testing.T) {
	raw := writeZIP(t, false, "ok", zip.FileHeader{Name: strings.Repeat("a", MaxPath)})
	b := Budget{Members: MaxMembers - 1, Bytes: MaxBytes - 2}
	count := 0
	p := ZIP(raw, &b, func(string, bool, []byte) Problem {
		count++
		return OK
	})
	if p != OK || count != 1 || b != (Budget{Members: MaxMembers, Bytes: MaxBytes}) {
		t.Fatalf("ZIP result %q, %d visits, budget %+v", p, count, b)
	}
	rejectZIP(t, raw, &Budget{Members: MaxMembers}, Limit)
	rejectZIP(t, raw, &Budget{Bytes: MaxBytes - 1}, Limit)
	rejectZIP(t, make([]byte, MaxPacked+1), &Budget{}, Limit)
}
