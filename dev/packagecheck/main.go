// Command packagecheck compares the actual trusted command with independently
// constructed wire bytes on short, non-executing local fixtures.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hokupod/sukashi/dev/fixtures"
)

type sample struct {
	mode, status, issue string
	args                []string
	items               []string
}

const inner = `{"schema":"sukashi.v1","status":"%s","entries":%d,"files":%d,"context":%d,"review":0,"suspicious":0,"issues":%d,"omitted":0,"records":[%s]}`

func result(id int, format, status, problem string, bound, reused bool, startup, excluded int, text string) string {
	return fmt.Sprintf(`{"id":%d,"format":"%s","status":"%s","problem":"%s","bound":%t,"reused":%t,"startup":%d,"uninspected":%d,"unicode":%s}`, id, format, status, problem, bound, reused, startup, excluded, text)
}

func clean(id int, format string, files int, bound, reused bool) string {
	return result(id, format, "clean", "none", bound, reused, 0, 0, fmt.Sprintf(inner, "clean", files, files, 0, 0, ""))
}

func (s sample) expected() string {
	return fmt.Sprintf(`{"schema":"sukashi.package.v1","scope":"listed_artifacts","mode":"%s","status":"%s","error":"%s","items":[%s]}`+"\n", s.mode, s.status, s.issue, strings.Join(s.items, ","))
}

// One short sentence per member makes the group count independent of the
// scanner's aggregation algorithm. The last member uses an unlisted format.
func bounded(write func(string, []byte) string) []sample {
	var files []fixtures.File
	var records []string
	for i := 1; i <= 96; i++ {
		files = append(files, fixtures.File{Name: fmt.Sprintf("line%d.txt", i), Text: "あ\u3000い"})
		records = append(records, fmt.Sprintf(`{"id":%d,"scope":"content","kind":"space","level":"context","count":1,"offset":3,"line":1,"column":2}`, i))
	}
	full := write("records.zip", fixtures.ZIP(files...))
	files = append(files, fixtures.File{Name: "extra.bin", Text: "note"})
	cut := write("omitted.zip", fixtures.ZIP(files...))
	detail := strings.Join(records, ",")
	read := fmt.Sprintf(inner, "findings", 96, 96, 96, 0, detail)
	partial := fmt.Sprintf(`{"schema":"sukashi.v1","status":"incomplete","entries":97,"files":96,"context":96,"review":0,"suspicious":0,"issues":1,"omitted":1,"records":[%s]}`, detail)
	var triple []string
	for id := 1; id <= 3; id++ {
		triple = append(triple, result(id, "zip", "findings", "none", false, false, 0, 0, read))
	}
	return []sample{
		{"inspect", "findings", "none", []string{"--", full, full, full}, triple},
		{"none", "incomplete", "output_limit", []string{"--", full, full, full, full}, nil},
		{"inspect", "incomplete", "none", []string{"--", cut}, []string{result(1, "zip", "incomplete", "none", false, false, 0, 1, partial)}},
	}
}

func cases(dir string) ([]sample, error) {
	var writeErr error
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if writeErr == nil {
			writeErr = os.WriteFile(p, b, 0600)
		}
		return p
	}
	zip := func(name, body string) []byte {
		return fixtures.ZIP(fixtures.File{Name: name, Text: body})
	}
	npm, uv := fixtures.NPM("普通の文書"), fixtures.Wheel("普通の文書")
	n := write("notes.tgz", npm)
	w := write(fixtures.WheelName, uv)
	lock := write("package-lock.json", fixtures.NPMLock(npm))
	ul := write("uv.lock", fixtures.UVLock(uv))
	plain := write("plain.zip", zip("Visible instructions.txt", "普通の文書"))
	contextual := write("Visible instructions.zip", zip("note.txt", "\u845b\U000e0100"))
	binary := write("unknown.zip", zip("note.bin", "ordinary"))
	hook := write("startup.zip", zip("note.pth", ""))
	other := write("different.tgz", fixtures.NPM("other"))
	wrongLock := write("different.lock", fixtures.UVLock(fixtures.Wheel("other")))
	bad := write("cut.tgz", npm[:len(npm)-1])
	alias := write("alias.zip", fixtures.ZIP(fixtures.File{Name: "A.txt"}, fixtures.File{Name: "a.txt"}))
	missing := filepath.Join(dir, "missing.zip")
	chars := fmt.Sprintf(inner, "findings", 1, 1, 1, 0, `{"id":1,"scope":"content","kind":"variation","level":"context","count":1,"offset":3,"line":1,"column":2}`)
	unknown := fmt.Sprintf(inner, "incomplete", 1, 0, 0, 1, `{"id":1,"scope":"content","kind":"unsupported_format","level":"incomplete","count":1,"offset":0,"line":1,"column":1}`)
	fail := func(format, problem string) []string {
		return []string{result(1, format, "incomplete", problem, false, false, 0, 0, "null")}
	}
	tests := []sample{
		{"none", "incomplete", "usage", nil, nil},
		{"none", "incomplete", "input", []string{"--", missing}, nil},
		{"inspect", "clean", "none", []string{"--", plain, n, w}, []string{clean(1, "zip", 1, false, false), clean(2, "tgz", 2, false, false), clean(3, "whl", 4, false, false)}},
		{"inspect", "findings", "none", []string{"--", contextual}, []string{result(1, "zip", "findings", "none", false, false, 0, 0, chars)}},
		{"inspect", "incomplete", "none", []string{"--", binary}, []string{result(1, "zip", "incomplete", "none", false, false, 0, 1, unknown)}},
		{"inspect", "findings", "none", []string{"--", hook}, []string{result(1, "zip", "findings", "none", false, false, 1, 0, fmt.Sprintf(inner, "clean", 1, 1, 0, 0, ""))}},
		{"inspect", "incomplete", "none", []string{"--", bad}, fail("tgz", "malformed")},
		{"inspect", "incomplete", "none", []string{"--", alias}, fail("zip", "duplicate")},
		{"npm", "clean", "none", []string{"npm", "--", lock, n, n}, []string{clean(1, "tgz", 2, true, false), clean(2, "tgz", 2, true, true)}},
		{"npm", "incomplete", "none", []string{"npm", "--", lock, other}, fail("tgz", "binding")},
		{"uv", "clean", "none", []string{"uv", "--", ul, w, w}, []string{clean(1, "whl", 4, true, false), clean(2, "whl", 4, true, true)}},
		{"uv", "incomplete", "none", []string{"uv", "--", wrongLock, w}, fail("whl", "binding")},
		{"none", "incomplete", "lock", []string{"uv", "--", lock, w}, nil},
	}
	return append(tests, bounded(write)...), writeErr
}

type capture struct {
	data     bytes.Buffer
	overflow bool
}

func (c *capture) Write(p []byte) (int, error) {
	if c.data.Len()+len(p) > 32768 {
		c.overflow = true
		return 0, fmt.Errorf("capture too large")
	}
	return c.data.Write(p)
}

func verify(bin, dir string) bool {
	tests, err := cases(dir)
	if err != nil {
		return false
	}
	largest := 0
	for i, s := range tests {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		cmd := exec.CommandContext(ctx, bin, append([]string{"package"}, s.args...)...)
		cmd.Env = []string{"LC_ALL=C", "TZ=UTC"}
		var out, diagnostics capture
		cmd.Stdout, cmd.Stderr = &out, &diagnostics
		err := cmd.Run()
		cancel()
		want := map[string]int{"clean": 0, "findings": 1, "incomplete": 2}[s.status]
		if (err != nil && want == 0) || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want ||
			out.overflow || diagnostics.overflow || diagnostics.data.Len() != 0 || out.data.String() != s.expected() {
			fmt.Fprintf(os.Stderr, "FAIL local package case %d\n", i+1)
			return false
		}
		largest = max(largest, out.data.Len())
	}
	fmt.Printf("PASS package CLI cases=%d exact stdout, stderr and exit, largest=%d bytes\n", len(tests), largest)
	return true
}

func run() bool {
	bin := flag.String("bin", "", "absolute path of a trusted scanner")
	keep := flag.String("fixtures", "", "optional new absolute test directory")
	flag.Parse()
	if flag.NArg() != 0 || !filepath.IsAbs(*bin) || filepath.Clean(*bin) != *bin {
		return false
	}
	if *keep != "" {
		if !filepath.IsAbs(*keep) || filepath.Clean(*keep) != *keep || os.Mkdir(*keep, 0700) != nil {
			return false
		}
		return verify(*bin, *keep)
	}
	d, err := os.MkdirTemp("", "sukashi-package-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(d)
	return verify(*bin, d)
}
func main() {
	if !run() {
		os.Exit(1)
	}
}
