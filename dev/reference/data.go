// Command reference checks the development probe and CLI against pinned public
// Unicode examples. Its inputs must be trusted data and trusted executables.
package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

type source uint8

const (
	properties source = iota
	pairs
	emoji
	license
)

// Deliberately separate from the generator's manifest.
var sources = []struct {
	kind         source
	path, digest string
}{
	{properties, "18.0.0/ucd/DerivedCoreProperties.txt", "09c928886a178fcafd93c29e4bd59073a058e5a100b716d425cb563ab50f68c9"},
	{properties, "18.0.0/ucd/PropList.txt", "f438f532e8737bb8a2702126cdf9c4af5e357c58c7acf9d9eb2fc7c1a1d955d6"},
	{properties, "18.0.0/ucd/extracted/DerivedGeneralCategory.txt", "d6b151d2d40ee9b1876d26f417980f45ffae47b6055ccf7203cb31f07a030f94"},
	{pairs, "18.0.0/ucd/StandardizedVariants.txt", "c7ae634a7e2bb0932258548a1e81df984fbb38e30cecf4269391d6a4f94581ac"},
	{pairs, "18.0.0/ucd/emoji/emoji-variation-sequences.txt", "ff1707564aa1f1b2fcf4ec92d609d4cb26940bc0d4dcf07f5328ad6879e84da3"},
	{pairs, "IVD_Sequences-2026-08-03.txt", "2b466659c2bfde1c52e60bd9fc883ab14dfa5c583df024b80352420265d2cd87"},
	{emoji, "18.0.0/emoji/emoji-sequences.txt", "1823dce71f3dd9cb0ad1976797baee4ffbdc1909756f43af8ce4c57f732843a4"},
	{emoji, "18.0.0/emoji/emoji-zwj-sequences.txt", "f61b5213bdf85a57741a9f903cb38d0f39a3d13be6ff4aca3b39857e859a9191"},
	{license, "LICENSE.txt", "e7a93b009565cfce55919a381437ac4db883e9da2126fa28b91d12732bc53d96"},
}

var invalid = errors.New("invalid reference data")

func pinned(path, digest string) (string, error) {
	const limit = 2 << 20
	real, err := filepath.EvalSymlinks(path)
	if err != nil || real != path {
		return "", invalid
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return "", invalid
	}
	f, err := os.Open(path)
	if err != nil {
		return "", invalid
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if f.Close() != nil || err != nil || len(data) > limit || fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return "", invalid
	}
	return string(data), nil
}

type set map[string]bool

type data struct {
	props                  map[string][]rune
	pairs, emoji, ordinary set
}

func newData() data {
	d := data{make(map[string][]rune), make(set), make(set), make(set)}
	for _, layer := range layers {
		d.props[layer.property] = nil
	}
	return d
}

func load(root string) (data, error) {
	db := newData()
	for i, file := range sources {
		text, err := pinned(filepath.Join(root, file.path), file.digest)
		if err != nil || (file.kind != license && db.parse(file.kind, text) != nil) {
			return data{}, fmt.Errorf("data file %d", i+1)
		}
	}
	return db, nil
}

func scalar(field string) rune {
	n, err := strconv.ParseUint(field, 16, 21)
	if err != nil || !utf8.ValidRune(rune(n)) {
		return -1
	}
	return rune(n)
}

func (d data) parse(src source, text string) error {
	for line := range strings.Lines(text) {
		body, _, _ := strings.Cut(line, "#")
		if strings.TrimSpace(body) == "" {
			continue
		}
		fields := strings.SplitN(body, ";", 3)
		if len(fields) < 2 {
			return invalid
		}
		field, kind := strings.TrimSpace(fields[0]), strings.TrimSpace(fields[1])
		if src == properties {
			if _, wanted := d.props[kind]; !wanted {
				continue
			}
		}
		seq := strings.Fields(field)
		if src == properties || (src == emoji && kind == "Basic_Emoji" && len(seq) == 1) {
			first, last, span := strings.Cut(field, "..")
			lo, hi := scalar(first), scalar(first)
			if span {
				hi = scalar(last)
			}
			if lo < 0 || hi < lo {
				return invalid
			}
			for r := lo; r <= hi; r++ {
				if src == properties {
					d.props[kind] = append(d.props[kind], r)
				} else {
					if !utf8.ValidRune(r) || r == 0 || r == '/' {
						return invalid
					}
					d.ordinary[string(r)] = true
				}
			}
			continue
		}
		if len(seq) < 2 || len(seq) > 32 {
			return invalid
		}
		var s strings.Builder
		for _, hex := range seq {
			r := scalar(hex)
			if r <= 0 || r == '/' {
				return invalid
			}
			s.WriteRune(r)
		}
		if src == pairs {
			if len(seq) != 2 {
				return invalid
			}
			d.pairs[s.String()] = true
			continue
		}
		switch kind {
		case "Basic_Emoji", "Emoji_Keycap_Sequence", "RGI_Emoji_Tag_Sequence", "RGI_Emoji_ZWJ_Sequence":
			d.emoji[s.String()] = true
		case "RGI_Emoji_Flag_Sequence", "RGI_Emoji_Modifier_Sequence":
			d.ordinary[s.String()] = true
		default:
			return invalid
		}
	}
	return nil
}
