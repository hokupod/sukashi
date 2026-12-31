package pins_test

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/hokupod/sukashi/internal/pins"
)

const (
	uvFilename = "test_lib-1.2.0-py3-none-any.whl"
	uvOther    = "test_lib-1.2.0-cp312-cp312-manylinux_2_28_x86_64.whl"
	uvSource   = "test_lib-1.2.0.tar.gz"
	uvHeader   = `version = 1
revision = 3
requires-python = ">=3.11"

`
	uvPackage = `[[package]]
name = "test-lib"
version = "1.2.0"
source = { registry = "https://pypi.org/simple" }
`
	uvRoot = `[[package]]
name = "project"
version = "0.1.0"
source = { virtual = "." }
dependencies = [
    { name = "test-lib" },
]

[package.metadata]
requires-dist = [{ name = "test-lib", specifier = ">=1.2" }]
`
)

func uvRecord(filename, content string) string {
	return fmt.Sprintf(`{ url = "https://files.pythonhosted.org/packages/ab/cd/%s", hash = "sha256:%x", size = %d, upload-time = "2025-01-02T03:04:05.123Z" }`, filename, sha256.Sum256([]byte(content)), len(content))
}

func TestUVMatch(t *testing.T) {
	raw := uvHeader + uvRoot + "\n" + uvPackage +
		"sdist = " + uvRecord(uvSource, "source") + "\nwheels = [\n    " +
		uvRecord(uvFilename, "text") + ",\n    " + uvRecord(uvOther, "note") + ",\n]\n"
	sum := sha256.Sum256([]byte("text"))
	other := sha256.Sum256([]byte("note"))
	for _, raw := range []string{raw, strings.ReplaceAll(raw, "\n", "\r\n")} {
		u, ok := pins.ParseUV([]byte(raw))
		if !ok {
			t.Fatal("valid lock rejected")
		}
		if !u.Match("Test_Lib", "1.2.0", uvFilename, sum, 4) ||
			!u.Match("test-lib", "1.2.0", uvOther, other, 4) {
			t.Fatal("listed wheel not matched")
		}
		if u.Match("project", "1.2.0", uvFilename, sum, 4) ||
			u.Match("test-lib", "1.2", uvFilename, sum, 4) ||
			u.Match("test-lib", "1.2.0", uvOther, sum, 4) ||
			u.Match("test-lib", "1.2.0", uvFilename, other, 4) ||
			u.Match("test-lib", "1.2.0", uvFilename, sum, 3) ||
			u.Match("test-lib", "1.2.0", uvSource, sha256.Sum256([]byte("source")), 6) {
			t.Fatal("unlisted combination matched")
		}
	}
}

func TestUVMinimal(t *testing.T) {
	record := strings.Replace(uvRecord(uvFilename, "text"), `, upload-time = "2025-01-02T03:04:05.123Z"`, "", 1)
	raw := "version = 1\n" + uvPackage + "wheels = [" + record + "]"
	sum := sha256.Sum256([]byte("text"))
	u, ok := pins.ParseUV([]byte(raw))
	if !ok || !u.Match("test.lib", "1.2.0", uvFilename, sum, 4) {
		t.Fatal("minimal wheel not matched")
	}
	boundary := raw + strings.Repeat("\n", (1<<20)-len(raw))
	if u, ok := pins.ParseUV([]byte(boundary)); !ok || !u.Match("test-lib", "1.2.0", uvFilename, sum, 4) {
		t.Fatal("valid lock at byte limit rejected")
	}
}

func TestUVPackageAssociation(t *testing.T) {
	const file = "tool-2.1rc1-1-py2.py3-none-any.whl"
	raw := uvHeader + uvPackage + "wheels = [" + uvRecord(uvFilename, "text") + "]\n" +
		`[[package]]
name = "tool"
version = "2.1rc1"
source = { registry = "https://pypi.org/simple" }
dependencies = [{ name = "test-lib" }]
wheels = [` + uvRecord(file, "data") + "]\n"
	u, ok := pins.ParseUV([]byte(raw))
	sum := sha256.Sum256([]byte("data"))
	if !ok || !u.Match("tool", "2.1rc1", file, sum, 4) ||
		u.Match("test-lib", "2.1rc1", file, sum, 4) ||
		u.Match("tool", "1.2.0", file, sum, 4) {
		t.Fatal("wheel did not stay bound to its package and version")
	}
}

func TestUVRejectWholeInput(t *testing.T) {
	record := uvRecord(uvFilename, "text")
	wheel := "wheels = [\n    " + record + ",\n]\n"
	raw := uvHeader + uvPackage + wheel
	sum := sha256.Sum256([]byte("text"))
	dep := `{ name = "test-lib" },`
	for label, invalid := range map[string]string{
		"empty":                     "",
		"header only":               uvHeader,
		"unsupported version":       strings.Replace(raw, "version = 1", "version = 2", 1),
		"unsupported revision":      strings.Replace(raw, "revision = 3", "revision = 20", 1),
		"invalid python constraint": strings.Replace(raw, ">=3.11", ">=3.", 1),
		"unknown section":           raw + "[other]\n",
		"duplicate header":          "version = 1\n" + raw,
		"duplicate filename":        strings.Replace(raw, record, record+",\n    "+uvRecord(uvFilename, "note"), 1),
		"duplicate hash":            strings.Replace(raw, record, record+",\n    "+uvRecord(uvOther, "text"), 1),
		"duplicate package":         raw + uvPackage + wheel,
		"duplicate key":             strings.Replace(raw, "size = 4", "size = 4, size = 4", 1),
		"unknown source":            strings.Replace(raw, "pypi.org", "example.test", 1),
		"unknown host":              strings.Replace(raw, "files.pythonhosted.org", "files.example.test", 1),
		"scheme":                    strings.Replace(raw, "https://files", "http://files", 1),
		"URL parameters":            strings.Replace(raw, uvFilename, uvFilename+"?section=1", 1),
		"missing digest":            strings.Replace(raw, fmt.Sprintf(`, hash = "sha256:%x"`, sum), "", 1),
		"weak digest":               strings.Replace(raw, "sha256:", "sha1:", 1),
		"short digest":              strings.Replace(raw, fmt.Sprintf("%x", sum), "1234", 1),
		"no size":                   strings.Replace(raw, ", size = 4", "", 1),
		"invalid size":              strings.Replace(raw, "size = 4", "size = 0", 1),
		"out of range":              strings.Replace(raw, "size = 4", "size = 9223372036854775808", 1),
		"invalid date":              strings.Replace(raw, "2025-01-02", "2025-02-30", 1),
		"filename name":             strings.Replace(raw, uvFilename, "other-1.2.0-py3-none-any.whl", 1),
		"filename version":          strings.Replace(raw, uvFilename, "test_lib-1.2.1-py3-none-any.whl", 1),
		"no tags":                   strings.Replace(raw, uvFilename, "test_lib-1.2.0.whl", 1),
		"duplicate roots":           raw + uvRoot + strings.Replace(uvRoot, "project", "second", 1),
		"duplicate dependency":      raw + strings.Replace(uvRoot, dep, dep+"\n    "+dep, 1),
		"unfinished dependencies":   raw + strings.Replace(uvRoot, dep, strings.TrimSuffix(dep, ","), 1),
		"metadata mismatch":         raw + strings.Replace(uvRoot, `"test-lib", specifier`, `"other", specifier`, 1),
		"unlisted root dependency":  raw + strings.ReplaceAll(uvRoot, "test-lib", "another"),
		"source only":               uvHeader + uvPackage + "sdist = " + uvRecord(uvSource, "source") + "\n",
		"source mismatch":           uvHeader + uvPackage + "sdist = " + uvRecord("other-1.2.0.tar.gz", "source") + "\n" + wheel,
		"no wheels":                 uvHeader + uvPackage + "wheels = []\n",
		"unfinished":                strings.TrimSuffix(raw, "]\n"),
		"size limit":                raw + strings.Repeat("\n", (1<<20)-len(raw)+1),
	} {
		t.Run(label, func(t *testing.T) {
			u, ok := pins.ParseUV([]byte(invalid))
			if ok || u.Match("test-lib", "1.2.0", uvFilename, sum, 4) {
				t.Fatal("incomplete input yielded a usable pin")
			}
		})
	}
}
