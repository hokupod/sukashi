package pins

import (
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	m, ok := PackageJSON([]byte(`{"name":"@team/note","version":"1.0.0","scripts":{"prepare":""},"keywords":["text"]}`))
	if !ok || !m.Valid() || !m.Startup {
		t.Fatal("startup review")
	}
	for _, data := range []string{`{}{}`, `{"name":"one","\u006eame":"two"}`, `{"scripts":{"prepare":1}}`, `{"nested":{"a":1,"a":2}}`, `{"scripts":false}`, "\xff", strings.Repeat("[", 34) + strings.Repeat("]", 34), strings.Repeat(" ", 256<<10) + "{}"} {
		if _, ok := PackageJSON([]byte(data)); ok {
			t.Fatal("invalid metadata accepted")
		}
	}
}

func TestNPMIdentity(t *testing.T) {
	digest := sha512.Sum512([]byte("text"))
	sri := base64.StdEncoding.EncodeToString(digest[:])
	entry := fmt.Sprintf(`{"version":"1.0.0","resolved":"https://registry.npmjs.org/@team/note/-/note-1.0.0.tgz","integrity":"sha512-%s"}`, sri)
	top := `{"lockfileVersion":3,"packages":{"":{},"node_modules/@team/note":` + entry
	one := top + "}}"
	two := top + `,"node_modules/neutral/node_modules/@team/note":` + entry + "}}"
	for _, s := range []string{one, two} {
		p, ok := ParseNPM([]byte(s))
		if !ok || !p.Match("@team/note", "1.0.0", digest) || p.Match("@team/note", "1.0.1", digest) || p.Match("note", "1.0.0", digest) || p.Match("@team/note", "1.0.0", sha512.Sum512(nil)) {
			t.Fatal("wrong identity or digest")
		}
	}
	other := sha512.Sum512(nil)
	bad := []string{
		top + `,"node_modules/@team/note":` + entry + "}}",
		strings.Replace(two, sri, base64.StdEncoding.EncodeToString(other[:]), 1),
		strings.Repeat(" ", MaxLock) + one,
	}
	for _, r := range [][2]string{{"3,", "2,"}, {"\"version\"", "\"link\":true,\"version\""}, {"https:", "http:"}, {"sha512-", "sha1-"}, {"note-1.0.0.tgz", "other.tgz"}, {sri, sri[1:]}, {"node_modules", "vendor"}, {"1.0.0", "01.0.0"}} {
		bad = append(bad, strings.Replace(one, r[0], r[1], 1))
	}
	for i, s := range bad {
		if _, ok := ParseNPM([]byte(s)); ok {
			t.Fatalf("accepted unsupported lock %d", i)
		}
	}
}
