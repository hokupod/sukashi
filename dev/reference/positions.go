package main

import (
	"bytes"
	"fmt"
	"unicode/utf8"
)

// Overlay low priorities first. Each membership contributes its probe bit
// even when another property determines the isolated classification.
var layers = []struct {
	property string
	bit      uint16
	verdict  string
}{
	{"Zs", 256, "space\treview"},
	{"Cc", 64, "control\tsuspicious"},
	{"Zp", 512, "separator\tsuspicious"},
	{"Zl", 512, "separator\tsuspicious"},
	{"Noncharacter_Code_Point", 16, "noncharacter\tsuspicious"},
	{"Cf", 32, "format\treview"},
	{"Co", 128, "private_use\treview"},
	{"Default_Ignorable_Code_Point", 1, "default_ignorable\treview"},
	{"Join_Control", 4, "join_control\treview"},
	{"Variation_Selector", 8, "variation\treview"},
	{"Bidi_Control", 2, "bidi\tsuspicious"},
}

type point struct {
	mask          uint16
	content, name string
}

const none = "-\t-"
const excluded = "excluded\texcluded"

func classify(props map[string][]rune) map[rune]point {
	result := make(map[rune]point)
	for _, layer := range layers {
		for _, r := range props[layer.property] {
			result[r] = point{result[r].mask | layer.bit, layer.verdict, layer.verdict}
		}
	}
	override := func(r rune, content, name string) { result[r] = point{result[r].mask, content, name} }
	override(0, "nul_or_binary\tincomplete", excluded)
	override('/', none, excluded)
	override('\t', none, "control\tsuspicious")
	override('\n', none, "control\tsuspicious")
	override(' ', none, none)
	override(0x2800, "blank\treview", "blank\treview")
	override(0x3000, "space\tcontext", "space\tcontext")
	override(0xFEFF, "bom\tcontext", "bom\treview")
	override(0xE0001, "tag\treview", "tag\treview")
	for r := rune(0xE0020); r <= 0xE007F; r++ {
		override(r, "tag\treview", "tag\treview")
	}
	for r := rune(0xD800); r <= 0xDFFF; r++ {
		override(r, excluded, excluded)
	}
	return result
}

type coverage struct{ rows, content, name int }

func positionsTSV(table map[rune]point) ([]byte, coverage) {
	var out bytes.Buffer
	var counts coverage
	var first rune
	var previous point
	for cp := rune(0); cp <= utf8.MaxRune; cp++ {
		p, ok := table[cp]
		if !ok {
			p = point{0, none, none}
		}
		if p.content != excluded {
			counts.content++
		}
		if p.name != excluded {
			counts.name++
		}
		if cp > 0 && p != previous {
			fmt.Fprintf(&out, "%d\t%d\t%d\t%s\t%s\n", first, cp-1, previous.mask, previous.content, previous.name)
			first = cp
			counts.rows++
		}
		previous = p
	}
	fmt.Fprintf(&out, "%d\t%d\t%d\t%s\t%s\n", first, utf8.MaxRune, previous.mask, previous.content, previous.name)
	counts.rows++
	return out.Bytes(), counts
}
