package pins

import (
	"encoding/hex"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// UV indexes only wheel records. The zero value never matches.
type UV struct {
	wheels map[string]uvPin
}

type uvPin struct {
	name, version string
	digest        [32]byte
	size          int64
}

const (
	uvName    = `[a-z0-9]+(?:-[a-z0-9]+)*`
	uvNumber  = `(?:0|[1-9][0-9]*)`
	uvVersion = uvNumber + `(?:\.` + uvNumber + `)*(?:(?:a|b|rc)` + uvNumber + `)?(?:\.post` + uvNumber + `)?(?:\.dev` + uvNumber + `)?`
	uvBound   = `(?:>=|<=|==|!=|>|<)` + uvVersion
	uvSpec    = uvBound + `(?:, ?` + uvBound + `)*`
	uvTag     = `[A-Za-z0-9_]+(?:\.[A-Za-z0-9_]+)*`
	uvURL     = `https://files\.pythonhosted\.org/packages/(?:[A-Za-z0-9_-]+/)*([A-Za-z0-9_.-]+)`
	uvStamp   = `[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?Z`
)

var (
	uvPackageName    = regexp.MustCompile(`^name = "(` + uvName + `)"$`)
	uvPackageVersion = regexp.MustCompile(`^version = "(` + uvVersion + `)"$`)
	uvPython         = regexp.MustCompile(`^"` + uvSpec + `"$`)
	uvDependency     = regexp.MustCompile(`^\{ name = "(` + uvName + `)" \}$`)
	uvRequirement    = regexp.MustCompile(`^\{ name = "(` + uvName + `)"(?:, specifier = "` + uvSpec + `")? \}$`)
	uvArtifact       = regexp.MustCompile(`^\{ url = "` + uvURL + `", hash = "sha256:([a-f0-9]{64})", size = ([1-9][0-9]{0,18})(?:, upload-time = "(` + uvStamp + `)")? \}$`)
	uvTags           = regexp.MustCompile(`^(?:[0-9][A-Za-z0-9_]*-)?` + uvTag + `-` + uvTag + `-` + uvTag + `\.whl$`)
	uvMetadataName   = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	uvSeparators     = regexp.MustCompile(`[-_.]+`)
)

// Match normalizes only the metadata name using the Python package index rules.
func (u UV) Match(name, version, filename string, digest [32]byte, size int64) bool {
	pin, ok := u.wheels[filename]
	if !ok || pin.version != version || pin.digest != digest || pin.size != size {
		return false
	}
	return len(name) <= 255 && uvMetadataName.MatchString(name) &&
		pin.name == uvSeparators.ReplaceAllString(strings.ToLower(name), "-")
}

// ParseUV accepts generated uv.lock v1 up to 1 MiB in field order, with
// optional revision 1-3, PyPI wheels and at most one virtual project.
// It validates .tar.gz declarations without indexing them. Dependency names
// must resolve. It does not evaluate version constraints or platform tags.
func ParseUV(raw []byte) (UV, bool) {
	if len(raw) > MaxLock {
		return UV{}, false
	}
	p := uvInput(strings.TrimLeft(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n"))
	if p.line() != "version = 1" {
		return UV{}, false
	}
	if p.take("revision = ") {
		switch p.line() {
		case "1", "2", "3":
		default:
			return UV{}, false
		}
	}
	if p.take("requires-python = ") && !uvPython.MatchString(p.line()) {
		return UV{}, false
	}

	wheels := make(map[string]uvPin)
	seen := make(map[string]bool)
	refs := make(map[string]bool)
	hashes := make(map[[32]byte]bool)
	root := ""
	for p != "" {
		if p.line() != "[[package]]" {
			return UV{}, false
		}
		n := uvPackageName.FindStringSubmatch(p.line())
		v := uvPackageVersion.FindStringSubmatch(p.line())
		if n == nil || v == nil || len(n[1]) > 255 || len(v[1]) > 64 || seen[n[1]] {
			return UV{}, false
		}
		name, version := n[1], v[1]
		seen[name] = true
		source := p.line()
		deps, ok := p.names("dependencies", uvDependency)
		if !ok || deps[name] {
			return UV{}, false
		}
		maps.Copy(refs, deps)
		switch source {
		case `source = { virtual = "." }`:
			if root != "" {
				return UV{}, false
			}
			root = name
			if p.take("[package.metadata]\n") {
				required, ok := p.names("requires-dist", uvRequirement)
				if !ok || len(required) == 0 || !maps.Equal(required, deps) {
					return UV{}, false
				}
			}
			continue
		case `source = { registry = "https://pypi.org/simple" }`:
		default:
			return UV{}, false
		}

		stem := strings.ReplaceAll(name, "-", "_") + "-" + version
		if p.take("sdist = ") {
			file, pin, ok := uvRecord(p.line())
			if !ok || hashes[pin.digest] || (file != stem+".tar.gz" && file != name+"-"+version+".tar.gz") {
				return UV{}, false
			}
			hashes[pin.digest] = true
		}
		rows, ok := p.list("wheels")
		if !ok || len(rows) == 0 {
			return UV{}, false
		}
		for _, row := range rows {
			file, pin, ok := uvRecord(row)
			tags, match := strings.CutPrefix(file, stem+"-")
			_, duplicate := wheels[file]
			if !ok || !match || !uvTags.MatchString(tags) || duplicate || hashes[pin.digest] {
				return UV{}, false
			}
			pin.name, pin.version = name, version
			hashes[pin.digest] = true
			wheels[file] = pin
		}
	}
	for dep := range refs {
		if !seen[dep] || dep == root {
			return UV{}, false
		}
	}
	if len(wheels) == 0 {
		return UV{}, false
	}
	return UV{wheels: wheels}, true
}

func uvRecord(line string) (string, uvPin, bool) {
	m := uvArtifact.FindStringSubmatch(line)
	if m == nil || len(m[1]) > 255 {
		return "", uvPin{}, false
	}
	if m[4] != "" {
		if _, err := time.Parse(time.RFC3339Nano, m[4]); err != nil {
			return "", uvPin{}, false
		}
	}
	size, err := strconv.ParseInt(m[3], 10, 64)
	if err != nil {
		return "", uvPin{}, false
	}
	pin := uvPin{size: size}
	_, err = hex.Decode(pin.digest[:], []byte(m[2]))
	return m[1], pin, err == nil
}

type uvInput string

func (p *uvInput) take(prefix string) bool {
	rest, ok := strings.CutPrefix(string(*p), prefix)
	if ok {
		*p = uvInput(rest)
	}
	return ok
}

func (p *uvInput) line() string {
	line, rest, _ := strings.Cut(string(*p), "\n")
	*p = uvInput(strings.TrimLeft(rest, "\n"))
	return line
}

// Lists contain one inline table or one comma-terminated table per line.
func (p *uvInput) list(key string) ([]string, bool) {
	if !p.take(key + " = [") {
		return nil, true
	}
	if line := p.line(); line != "" {
		row, ok := strings.CutSuffix(line, "]")
		return []string{strings.Trim(row, " \t")}, ok
	}
	var rows []string
	for *p != "" {
		line := p.line()
		if line == "]" {
			return rows, len(rows) > 0
		}
		row, ok := strings.CutSuffix(line, ",")
		if !ok || len(rows) >= 8192 {
			return nil, false
		}
		rows = append(rows, strings.TrimLeft(row, " \t"))
	}
	return nil, false
}

func (p *uvInput) names(key string, pattern *regexp.Regexp) (map[string]bool, bool) {
	rows, ok := p.list(key)
	if !ok {
		return nil, false
	}
	names := make(map[string]bool, len(rows))
	for _, row := range rows {
		m := pattern.FindStringSubmatch(row)
		if m == nil || names[m[1]] {
			return nil, false
		}
		names[m[1]] = true
	}
	return names, true
}
