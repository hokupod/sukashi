// Package artifact inspects only explicitly listed local archives.
// It does not retrieve dependencies or grant installation permission.
package artifact

import (
	"crypto/sha256"
	"crypto/sha512"
	"path"

	"github.com/hokupod/sukashi/internal/container"
	"github.com/hokupod/sukashi/internal/pins"
	"github.com/hokupod/sukashi/internal/scan"
	"github.com/hokupod/sukashi/packagewire"
	"github.com/hokupod/sukashi/report"
)

type versions struct{ scanner, policy, unicode, ivd string }

var current = versions{"0.2.0", "package-1", "18.0.0", "2026-08-03"}

type key struct {
	digest [32]byte
	format string
	versions
}
type cached struct {
	inspection
	cost container.Budget
}

type batch struct {
	mode   string
	npm    pins.NPM
	uv     pins.UV
	budget container.Budget
	cache  map[key]cached
	versions
}

func (b *batch) matches(in inspection, filename string, raw []byte, digest [32]byte) bool {
	switch b.mode {
	case "npm":
		return b.npm.Match(in.name, in.version, sha512.Sum512(raw))
	case "uv":
		return b.uv.Match(in.name, in.version, filename, digest, int64(len(raw)))
	default:
		return false
	}
}

func (b *batch) check(filename string, raw []byte) packagewire.Item {
	format := map[string]string{".tgz": "tgz", ".whl": "whl", ".zip": "zip"}[path.Ext(filename)]
	if format == "" {
		return packagewire.Item{Format: "unknown", Problem: "unsupported"}
	}
	out := packagewire.Item{Format: format}
	if !component(filename) {
		out.Problem = "path"
		return out
	}
	if b.mode == "npm" && format != "tgz" || b.mode == "uv" && format != "whl" {
		out.Problem = "binding"
		return out
	}
	k := key{sha256.Sum256(raw), format, b.versions}
	entry, hit := b.cache[k]
	if !hit {
		before := b.budget
		in, problem := inspect(raw, format, filename, b.mode == "npm", &b.budget)
		if problem != container.OK {
			out.Problem = string(problem)
			return out
		}
		entry = cached{in, container.Budget{Members: b.budget.Members - before.Members, Bytes: b.budget.Bytes - before.Bytes}}
	}

	// Even on a hit the lock and the bytes of this specific input must agree.
	if b.mode != "inspect" {
		if !b.matches(entry.inspection, filename, raw, k.digest) {
			out.Problem = "binding"
			return out
		}
		if hit {
			if b.budget.Members+entry.cost.Members > container.MaxMembers || b.budget.Bytes+entry.cost.Bytes > container.MaxBytes {
				out.Problem = "limit"
				return out
			}
			b.budget.Members += entry.cost.Members
			b.budget.Bytes += entry.cost.Bytes
		} else if entry.text.Status == report.Clean && entry.startup == 0 {
			b.cache[k] = entry
		}
		out.Bound = true
	}
	out.Reused = hit
	out.Problem = "none"
	out.Startup = entry.startup
	out.Uninspected = entry.uninspected
	out.Unicode = &entry.text
	return out
}

func Run(args []string) packagewire.Result {
	b := batch{mode: "inspect", cache: make(map[key]cached), versions: current}
	var lock string
	switch {
	case len(args) >= 2 && args[0] == "--":
		args = args[1:]
	case len(args) >= 4 && (args[0] == "npm" || args[0] == "uv") && args[1] == "--":
		b.mode, lock, args = args[0], args[2], args[3:]
	default:
		return packagewire.Failure("usage")
	}
	if len(args) > packagewire.MaxItems {
		return packagewire.Failure("limit")
	}
	if b.mode != "inspect" {
		raw, why := scan.ReadRegular(lock, pins.MaxLock)
		if why != "" {
			return packagewire.Failure(why)
		}
		var ok bool
		if b.mode == "npm" {
			b.npm, ok = pins.ParseNPM(raw)
		} else {
			b.uv, ok = pins.ParseUV(raw)
		}
		if !ok {
			return packagewire.Failure("lock")
		}
	}
	left := container.MaxPacked
	items := make([]packagewire.Item, 0, len(args))
	for _, name := range args {
		raw, why := scan.ReadRegular(name, left)
		if why != "" {
			return packagewire.Failure(why)
		}
		left -= len(raw)
		items = append(items, b.check(path.Base(name), raw))
	}
	return packagewire.New(b.mode, items)
}
