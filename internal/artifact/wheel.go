package artifact

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"io"
	"regexp"
	"strconv"
	"strings"
)

const maxMetadata = 256 << 10

type wheel struct {
	files         map[string]wheelFile
	prefix        string
	name, version string
	pure          bool
	record        []byte
}

type wheelFile struct {
	sum  [sha256.Size]byte
	size int
}

var (
	wheelName    = regexp.MustCompile(`^[a-zA-Z0-9]+(?:[-_.][a-zA-Z0-9]+)*$`)
	headerName   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)
	wheelVersion = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)*(?:(?:a|b|rc)[0-9]+)?(?:\.post[0-9]+)?(?:\.dev[0-9]+)?$`)
)

// A narrow, single-line metadata profile. Only the first header section
// identifies the wheel. No import or Python environment is involved.
func headers(data []byte, fields ...string) (map[string]string, bool) {
	if len(data) > maxMetadata {
		return nil, false
	}
	values := make(map[string]string, len(fields))
	for line := range bytes.SplitSeq(data, []byte{'\n'}) {
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if len(line) == 0 {
			break
		}
		if len(line) > 8192 || bytes.ContainsAny(line, "\x00\r") || line[0] == ' ' || line[0] == '\t' {
			return nil, false
		}
		key, value, ok := strings.Cut(string(line), ":")
		if !ok || !headerName.MatchString(key) {
			return nil, false
		}
		for _, field := range fields {
			if strings.EqualFold(key, field) {
				if _, exists := values[field]; exists {
					return nil, false
				}
				value = strings.Trim(value, " \t")
				if value == "" {
					return nil, false
				}
				values[field] = value
			}
		}
	}
	return values, len(values) == len(fields)
}

func (w *wheel) add(name string, dir bool, data []byte) bool {
	first, leaf, _ := strings.Cut(name, "/")
	info := strings.HasSuffix(strings.ToLower(first), ".dist-info")
	if info {
		if !strings.HasSuffix(first, ".dist-info") || w.prefix != "" && w.prefix != first {
			return false
		}
		w.prefix = first
	}
	if dir {
		return true
	}
	if w.files == nil {
		w.files = make(map[string]wheelFile)
	}
	w.files[name] = wheelFile{sha256.Sum256(data), len(data)}
	if !info {
		return true
	}
	switch leaf {
	case "WHEEL":
		h, ok := headers(data, "Wheel-Version", "Root-Is-Purelib", "Tag")
		w.pure = ok && h["Wheel-Version"] == "1.0" && h["Root-Is-Purelib"] == "true" && h["Tag"] == "py3-none-any"
		return w.pure
	case "METADATA":
		h, ok := headers(data, "Metadata-Version", "Name", "Version")
		switch h["Metadata-Version"] {
		case "2.1", "2.2", "2.3", "2.4", "2.5":
		default:
			return false
		}
		w.name, w.version = h["Name"], h["Version"]
		return ok && len(w.name) <= 214 && len(w.version) <= 64 && wheelName.MatchString(w.name) && wheelVersion.MatchString(w.version)
	case "RECORD":
		if len(data) > maxMetadata {
			return false
		}
		w.record = bytes.Clone(data)
	}
	return true
}

func (w *wheel) valid(filename string) bool {
	stem := strings.NewReplacer("-", "_", ".", "_").Replace(strings.ToLower(w.name)) + "-" + w.version
	if w.name == "" || !w.pure || w.prefix != stem+".dist-info" || filename != stem+"-py3-none-any.whl" || len(w.record) == 0 {
		return false
	}
	reader := csv.NewReader(bytes.NewReader(w.record))
	reader.FieldsPerRecord = 3
	seen := make(map[string]bool)
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return false
		}
		name, sum, size := row[0], row[1], row[2]
		actual, found := w.files[name]
		if !found || seen[name] {
			return false
		}
		seen[name] = true
		if name == w.prefix+"/RECORD" {
			if sum != "" || size != "" {
				return false
			}
			continue
		}
		if sum != "sha256="+base64.RawURLEncoding.EncodeToString(actual.sum[:]) || size != strconv.Itoa(actual.size) {
			return false
		}
	}
	return len(seen) == len(w.files)
}
