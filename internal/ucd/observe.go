//go:build sukashi_oracle

package ucd

import "unicode/utf8"

// EachPair and EachEmoji expose the finite sets only to a development build.
// Enumerating the trie itself also catches extra, unreachable and shared nodes.
func EachPair(visit func([]rune)) {
	for _, v := range pairs {
		p := []rune{rune(v >> 21), rune(v & ((1 << 21) - 1))}
		if !RegisteredPair(p[0], p[1]) {
			panic("unreachable pair")
		}
		visit(p)
	}
}

func EachEmoji(visit func([]rune)) {
	seen := make([]bool, len(nodes))
	used := make([]bool, len(edges))
	var walk func(int, []rune)
	walk = func(i int, prefix []rune) {
		if seen[i] || len(prefix) > 64 {
			panic("not a trie")
		}
		seen[i] = true
		node := nodes[i]
		if node.terminal {
			if len(prefix) < 2 || EmojiPrefix([]byte(string(prefix))) != len(string(prefix)) {
				panic("unreachable sequence")
			}
			visit(prefix)
		}
		prev := rune(-1)
		for k := node.start; k < node.stop; k++ {
			e := edges[k]
			if used[k] || e.scalar <= prev || !utf8.ValidRune(e.scalar) {
				panic("invalid edge")
			}
			used[k], prev = true, e.scalar
			walk(int(e.next), append(prefix, e.scalar))
		}
	}
	walk(0, nil)
	for _, group := range [][]bool{seen, used} {
		for _, ok := range group {
			if !ok {
				panic("unreachable data")
			}
		}
	}
}
