package artifact

import (
	"path"
	"strings"
	"unicode/utf8"

	"github.com/hokupod/sukashi/internal/container"
	"github.com/hokupod/sukashi/report"
)

type memberName struct {
	exact         string
	dir, explicit bool
}
type names map[string]memberName

// Accept a conservative, normalization-stable path alphabet. No host path
// operations, decoding, repair or locale-specific folding take place here.
func component(s string) bool {
	if s == "" || s[0] == ' ' || s[len(s)-1] == ' ' || s[len(s)-1] == '.' {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune(" ._+-@()[],!#$&=", r):
		case r >= 0x3041 && r <= 0x3096, r >= 0x30a1 && r <= 0x30fa, r == 0x30fc:
		case r >= 0x3400 && r <= 0x4dbf, r >= 0x4e00 && r <= 0x9fff:
		default:
			return false
		}
	}
	stem, _, _ := strings.Cut(s, ".")
	stem = strings.TrimRight(strings.ToLower(stem), " ")
	switch stem {
	case "aux", "con", "nul", "prn":
		return false
	}
	return !(len(stem) == 4 && (stem[:3] == "com" || stem[:3] == "lpt") && stem[3] >= '0' && stem[3] <= '9')
}

// Reserve implicit parent directories too. An explicit directory entry may
// follow its children once, provided its entire spelling agrees.
func (seen names) add(name string, dir bool) container.Problem {
	if len(name) > container.MaxPath {
		return container.Limit
	}
	if !utf8.ValidString(name) {
		return container.BadPath
	}
	if dir {
		name = strings.TrimSuffix(name, "/")
	}
	if strings.Count(name, "/") >= report.MaxDepth {
		return container.Limit
	}
	parts := strings.Split(name, "/")
	end := 0
	for j, s := range parts {
		if !component(s) {
			return container.BadPath
		}
		end += len(s)
		exact := name[:end]
		key := strings.ToLower(exact)
		last := j == len(parts)-1
		isDir := !last || dir
		old, ok := seen[key]
		if ok && (old.exact != exact || old.dir != isDir || last && old.explicit) {
			return container.Duplicate
		}
		seen[key] = memberName{exact, isDir, last || old.explicit}
		end++
	}
	return container.OK
}

func textMember(name string) bool {
	base := strings.ToLower(path.Base(name))
	switch base {
	case "readme", "license", "licence", "notice", "authors", "copying", "changelog", "makefile", "dockerfile", "gemfile", "rakefile", "metadata", "wheel", "record", "installer", "entry_points.txt", "py.typed", ".npmrc", ".gitignore", ".npmignore":
		return true
	}
	switch path.Ext(base) {
	case ".txt", ".md", ".mdx", ".rst", ".csv", ".tsv", ".xml", ".svg", ".html", ".htm", ".css", ".scss", ".less",
		".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".json", ".jsonl", ".map", ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf",
		".go", ".mod", ".sum", ".py", ".pyi", ".pth", ".start", ".rb", ".rs", ".java", ".c", ".cc", ".h", ".cpp", ".hpp", ".sh", ".bash", ".zsh", ".gyp", ".sql", ".graphql", ".vue", ".svelte":
		return true
	}
	return false
}

func startup(name string) bool {
	base := strings.ToLower(path.Base(name))
	switch base {
	case "binding.gyp", "sitecustomize.py", "usercustomize.py", ".npmrc":
		return true
	}
	return strings.HasSuffix(base, ".pth") || strings.HasSuffix(base, ".start")
}
