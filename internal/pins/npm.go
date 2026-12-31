package pins

import (
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"strings"
)

type npmKey struct{ name, version string }
type NPM struct{ sums map[npmKey][sha512.Size]byte }

// ParseNPM indexes package-lock v3 registry entries. A name/version must
// have a single SHA-512 SRI regardless of its installation locations.
func ParseNPM(raw []byte) (NPM, bool) {
	m, ok := parse(raw, MaxLock)
	if !ok || m["lockfileVersion"] != json.Number("3") {
		return NPM{}, false
	}
	for k := range m {
		switch k {
		case "name", "version", "requires", "lockfileVersion", "packages":
		default:
			return NPM{}, false
		}
	}
	packages, ok := m["packages"].(object)
	if !ok || len(packages) < 2 || len(packages) > 4097 {
		return NPM{}, false
	}
	if _, ok := packages[""].(object); !ok {
		return NPM{}, false
	}
	out := NPM{make(map[npmKey][sha512.Size]byte)}
	for location, rawEntry := range packages {
		if location == "" {
			continue
		}
		entry, ok := rawEntry.(object)
		if !ok {
			return NPM{}, false
		}
		key, sum, ok := npmEntry(location, entry)
		if !ok {
			return NPM{}, false
		}
		if prior, seen := out.sums[key]; seen && prior != sum {
			return NPM{}, false
		}
		out.sums[key] = sum
	}
	return out, true
}

func npmEntry(location string, entry object) (npmKey, [sha512.Size]byte, bool) {
	var zero [sha512.Size]byte
	rest, ok := strings.CutPrefix(location, "node_modules/")
	if !ok || len(location) > 4095 {
		return npmKey{}, zero, false
	}
	levels := strings.Split(rest, "/node_modules/")
	if len(levels) > 32 {
		return npmKey{}, zero, false
	}
	for _, s := range levels {
		if len(s) > 214 || !npmName.MatchString(s) {
			return npmKey{}, zero, false
		}
	}
	name := levels[len(levels)-1]
	version, _ := entry["version"].(string)
	if !validNPM(name, version) {
		return npmKey{}, zero, false
	}
	if explicit, exists := entry["name"]; exists && explicit != name {
		return npmKey{}, zero, false
	}
	for _, k := range []string{"link", "inBundle", "bundled"} {
		if v, exists := entry[k]; exists && v != false {
			return npmKey{}, zero, false
		}
	}
	base := name[strings.LastIndexByte(name, '/')+1:]
	want := "https://registry.npmjs.org/" + name + "/-/" + base + "-" + version + ".tgz"
	if entry["resolved"] != want {
		return npmKey{}, zero, false
	}
	sri, _ := entry["integrity"].(string)
	encoded, ok := strings.CutPrefix(sri, "sha512-")
	if !ok || len(encoded) != base64.StdEncoding.EncodedLen(sha512.Size) {
		return npmKey{}, zero, false
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(raw) != sha512.Size || base64.StdEncoding.EncodeToString(raw) != encoded {
		return npmKey{}, zero, false
	}
	return npmKey{name, version}, [sha512.Size]byte(raw), true
}

func (n NPM) Match(name, version string, digest [sha512.Size]byte) bool {
	sum, ok := n.sums[npmKey{name, version}]
	return ok && sum == digest
}
