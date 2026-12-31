// Package ucd indexes the exact property data shipped with this build.
// It never consults the host Unicode tables or loads data from a target.
package ucd

import "unicode/utf8"

type Flags uint16

const (
	Ignorable Flags = 1 << iota
	Bidi
	Join
	Selector
	Noncharacter
	Format
	Control
	Private
	Space
	LineSep
)

type span struct {
	lo, hi rune
	flags  Flags
}
type edge struct {
	scalar rune
	next   uint16
}
type node struct {
	start, stop uint16
	terminal    bool
}

// Properties returns the union. General_Category alone misses many selectors.
func Properties(r rune) Flags {
	if r < 128 {
		if r < 0 {
			return 0
		}
		if r < 32 || r == 127 {
			return Control
		}
		if r == 32 {
			return Space
		}
		return 0
	}
	lo, hi := 0, len(ranges)
	for lo < hi {
		m := (lo + hi) / 2
		s := ranges[m]
		if r < s.lo {
			hi = m
		} else if r > s.hi {
			lo = m + 1
		} else {
			return s.flags
		}
	}
	return 0
}

// RegisteredPair reports membership in the pinned standardized variants,
// emoji presentation sequences and IVD. It does not prove linguistic intent.
func RegisteredPair(base, selector rune) bool {
	if !utf8.ValidRune(base) || !utf8.ValidRune(selector) {
		return false
	}
	key := uint64(base)<<21 | uint64(selector)
	lo, hi := 0, len(pairs)
	for lo < hi {
		m := (lo + hi) / 2
		if pairs[m] < key {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo < len(pairs) && pairs[lo] == key
}

// EmojiPrefix returns the byte length of the longest listed sequence
// containing a format character or selector, or zero.
func EmojiPrefix(b []byte) int {
	n := nodes[0]
	pos, matched := 0, 0
	for pos < len(b) && n.start < n.stop {
		r, w := utf8.DecodeRune(b[pos:])
		lo, hi := int(n.start), int(n.stop)
		for lo < hi {
			m := (lo + hi) / 2
			if edges[m].scalar < r {
				lo = m + 1
			} else {
				hi = m
			}
		}
		if lo == int(n.stop) || edges[lo].scalar != r {
			break
		}
		n = nodes[edges[lo].next]
		pos += w
		if n.terminal {
			matched = pos
		}
	}
	return matched
}
