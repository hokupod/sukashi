// Package pins reads a narrow subset of local package metadata. Parsed
// identities stay in the process. They are never used as paths or output.
package pins

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"unicode/utf8"
)

const MaxLock = 1 << 20

type object = map[string]any

// Decode keys before checking for duplicates, even in unselected fields.
// Limit the object graph independently of the number of input bytes.
func parse(raw []byte, limit int) (object, bool) {
	if len(raw) > limit || !utf8.Valid(raw) {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	left := 65536
	var value func(int) (any, bool)
	value = func(depth int) (any, bool) {
		left--
		if left < 0 || depth > 32 {
			return nil, false
		}
		t, err := d.Token()
		if err != nil {
			return nil, false
		}
		switch t {
		case json.Delim('{'):
			m := object{}
			for d.More() {
				k, e := d.Token()
				s, ok := k.(string)
				if !ok || e != nil {
					return nil, false
				}
				if _, dup := m[s]; dup {
					return nil, false
				}
				v, ok := value(depth + 1)
				if !ok {
					return nil, false
				}
				m[s] = v
			}
			end, e := d.Token()
			return m, e == nil && end == json.Delim('}')
		case json.Delim('['):
			// No array value supplies a package identity.
			for d.More() {
				if _, ok := value(depth + 1); !ok {
					return nil, false
				}
			}
			end, e := d.Token()
			return []struct{}{}, e == nil && end == json.Delim(']')
		default:
			return t, true
		}
	}
	v, ok := value(0)
	m, isObject := v.(object)
	_, err := d.Token()
	return m, ok && isObject && err == io.EOF
}

type Manifest struct {
	Name    string
	Version string
	Startup bool
}

var (
	npmName    = regexp.MustCompile(`^(?:@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)
	npmVersion = regexp.MustCompile(`^(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)$`)
)

func validNPM(name, version string) bool {
	return len(name) <= 214 && len(version) <= 64 && npmName.MatchString(name) && npmVersion.MatchString(version)
}

// PackageJSON reads metadata, never script bodies as commands.
func PackageJSON(data []byte) (Manifest, bool) {
	m, ok := parse(data, 256<<10)
	if !ok {
		return Manifest{}, false
	}
	name, _ := m["name"].(string)
	version, _ := m["version"].(string)
	out := Manifest{Name: name, Version: version}
	if v, exists := m["scripts"]; exists {
		scripts, ok := v.(object)
		if !ok {
			return Manifest{}, false
		}
		for k, v := range scripts {
			if _, ok := v.(string); !ok {
				return Manifest{}, false
			}
			switch k {
			case "preinstall", "install", "postinstall", "prepublish", "preprepare", "prepare", "postprepare":
				out.Startup = true
			}
		}
	}
	return out, true
}

func (m Manifest) Valid() bool { return validNPM(m.Name, m.Version) }
