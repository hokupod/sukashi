// Package policy classifies UTF-8 scalars using the frozen Unicode tables.
// It never builds a string from a sequence of findings.
package policy

import (
	"bytes"
	"unicode/utf8"

	"github.com/hokupod/sukashi/internal/ucd"
	"github.com/hokupod/sukashi/report"
)

// Each group retains its first position only. This also keeps memory bounded
// when a very long ordinary text contains a large number of the same marker.
type groups []report.Record

func (g *groups) add(at report.Record, kind, level string) {
	for i := range *g {
		r := &(*g)[i]
		if r.Kind == kind && r.Level == level {
			r.Count++
			return
		}
	}
	at.Kind = kind
	at.Level = level
	at.Count = 1
	*g = append(*g, at)
}

func unsupported(b []byte) string {
	for _, sig := range []string{"\xff\xfe", "\xfe\xff", "\x00\x00\xfe\xff", "\x00\x00\xff\xfe"} {
		if bytes.HasPrefix(b, []byte(sig)) {
			return "unsupported_encoding"
		}
	}
	// A few strong signatures, not a universal binary or file type detector.
	for _, sig := range []string{"PK\x03\x04", "PK\x05\x06", "PK\x07\x08", "\x1f\x8b", "\xfd7zXZ\x00", "\x28\xb5\x2f\xfd", "\x7fELF", "%PDF-", "\x89PNG\r\n\x1a\n", "7z\xbc\xaf\x27\x1c"} {
		if bytes.HasPrefix(b, []byte(sig)) {
			return "unsupported_format"
		}
	}
	if len(b) >= 263 && (string(b[257:263]) == "ustar\x00" || string(b[257:263]) == "ustar ") {
		return "unsupported_format"
	}
	return ""
}

func hidden(r rune, f ucd.Flags) bool {
	return r == 0x2800 || f&(ucd.Ignorable|ucd.Format|ucd.Private|ucd.Selector|ucd.Join|ucd.Bidi) != 0
}

func classify(r rune, flags ucd.Flags, recognised, adjacent bool) (string, string) {
	level := report.Review
	if recognised {
		level = report.Context
	}
	if adjacent {
		level = report.Suspicious
	}
	switch {
	case flags&ucd.Bidi != 0:
		return "bidi", report.Suspicious
	case flags&ucd.Selector != 0:
		return "variation", level
	case flags&ucd.Join != 0:
		return "join_control", level
	case r == 0xe0001 || r >= 0xe0020 && r <= 0xe007f:
		return "tag", level
	case r == 0xfeff:
		return "bom", level
	case flags&ucd.Ignorable != 0:
		return "default_ignorable", level
	case flags&ucd.Private != 0:
		return "private_use", level
	case flags&ucd.Format != 0:
		return "format", level
	case r == 0x2800:
		return "blank", level
	case flags&ucd.Noncharacter != 0:
		return "noncharacter", report.Suspicious
	case flags&ucd.LineSep != 0:
		return "separator", report.Suspicious
	case flags&ucd.Control != 0:
		return "control", report.Suspicious
	case r == 0x3000:
		return "space", report.Context
	case flags&ucd.Space != 0:
		return "space", report.Review
	}
	return "", ""
}

// Inspect scans a single bounded name or file. false means content coverage
// was incomplete. Invalid bytes never become replacement characters.
func Inspect(out *report.Report, id int, scope string, b []byte) bool {
	var list groups
	at := report.Record{ID: id, Scope: scope, Line: 1, Column: 1}
	file := scope == report.Content
	if file {
		if kind := unsupported(b); kind != "" {
			at.Kind = kind
			at.Level = report.Incomplete
			at.Count = 1
			out.Add(at)
			return false
		}
	}
	complete := true
	prev := rune(-1)
	prevHidden := false
	emojiEnd := 0
	for at.Offset < len(b) {
		i := at.Offset
		r, w := utf8.DecodeRune(b[i:])
		next := i + w
		// The trie is queried only at a plausible start with a non-ASCII
		// continuation. The longest listed match wins.
		if i >= emojiEnd && next < len(b) && b[next] >= utf8.RuneSelf &&
			(r >= 0x80 || r == '#' || r == '*' || r >= '0' && r <= '9') {
			emojiEnd = i + ucd.EmojiPrefix(b[i:])
		}
		f := ucd.Properties(r)
		currentHidden := hidden(r, f)
		switch {
		case r == utf8.RuneError && w == 1:
			list.add(at, "invalid_utf8", report.Incomplete)
			complete = false
		case r == 0:
			list.add(at, "nul_or_binary", report.Incomplete)
			complete = false
		case r == ' ' || file && (r == '\n' || r == '\t' || r == '\r' && next < len(b) && b[next] == '\n'):
			// Normal source whitespace. CR alone and controls in names are findings.
		case f != 0 || r == 0x2800:
			known := i < emojiEnd || (r == 0xfeff && file && i == 0) ||
				(f&ucd.Selector != 0 && ucd.RegisteredPair(prev, r))
			adjacent := false
			if currentHidden {
				adjacent = prevHidden && i >= emojiEnd
				if next >= emojiEnd && next < len(b) {
					after, _ := utf8.DecodeRune(b[next:])
					adjacent = adjacent || hidden(after, ucd.Properties(after))
				}
			}
			kind, level := classify(r, f, known, adjacent)
			if kind != "" {
				list.add(at, kind, level)
			}
		}
		prev, prevHidden = r, currentHidden
		at.Offset = next
		if r == '\n' {
			at.Line++
			at.Column = 1
		} else {
			at.Column++
		}
	}
	for _, g := range list {
		out.Add(g)
	}
	return complete
}
