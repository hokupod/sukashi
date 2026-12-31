package artifact

import (
	"path"
	"strings"

	"github.com/hokupod/sukashi/internal/container"
	"github.com/hokupod/sukashi/internal/pins"
	"github.com/hokupod/sukashi/internal/policy"
	"github.com/hokupod/sukashi/report"
)

type inspection struct {
	text                 report.Report
	startup, uninspected int
	name, version        string
}

type visitor struct {
	inspection
	seen names
	npm  bool
	whl  *wheel
}

func (v *visitor) member(name string, dir bool, data []byte) container.Problem {
	if p := v.seen.add(name, dir); p != container.OK {
		return p
	}
	if v.npm && !(strings.HasPrefix(name, "package/") || dir && name == "package") {
		return container.Metadata
	}
	if v.whl != nil && !v.whl.add(name, dir, data) {
		return container.Metadata
	}
	r := &v.text
	r.Entries++
	policy.Inspect(r, r.Entries, report.Name, []byte(name))
	if dir {
		return container.OK
	}

	hook := startup(name)
	if strings.EqualFold(path.Base(name), "package.json") {
		m, ok := pins.PackageJSON(data)
		if !ok {
			return container.Metadata
		}
		hook = m.Startup
		if v.npm && name == "package/package.json" {
			if !m.Valid() {
				return container.Metadata
			}
			v.name, v.version = m.Name, m.Version
		}
	}
	if hook {
		v.startup++
	}
	if !textMember(name) {
		r.Add(report.Record{ID: r.Entries, Scope: report.Content, Level: report.Incomplete, Kind: "unsupported_format", Count: 1, Line: 1, Column: 1})
		v.uninspected++
	} else if !policy.Inspect(r, r.Entries, report.Content, data) {
		v.uninspected++
	} else {
		r.Files++
	}
	return container.OK
}

func inspect(raw []byte, format, filename string, npm bool, budget *container.Budget) (inspection, container.Problem) {
	v := visitor{inspection: inspection{text: report.New()}, seen: names{}, npm: npm}
	read := container.ZIP
	switch format {
	case "tgz":
		read = container.TGZ
	case "whl":
		v.whl = &wheel{}
	case "zip":
	default:
		return inspection{}, container.Unsupported
	}
	if p := read(raw, budget, v.member); p != container.OK {
		return inspection{}, p
	}
	if v.npm && v.name == "" {
		return inspection{}, container.Metadata
	}
	if v.whl != nil {
		if !v.whl.valid(filename) {
			return inspection{}, container.Metadata
		}
		v.name, v.version = v.whl.name, v.whl.version
	}
	if v.text.Entries == 0 {
		return inspection{}, container.Malformed
	}
	if v.text.Files == 0 && v.text.Issues == 0 {
		v.text.Add(report.Record{Scope: report.Run, Kind: "no_files", Level: report.Incomplete, Count: 1})
	}
	v.text.Finish()
	return v.inspection, container.OK
}
