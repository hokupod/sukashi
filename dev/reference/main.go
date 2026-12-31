package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"
)

func main() {
	if err := verify(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "FAIL", err)
		os.Exit(1)
	}
}

func verify(args []string) error {
	if len(args) != 3 && len(args) != 4 {
		return errors.New("usage: reference ABS_UCD_DIR ABS_OBSERVE ABS_SCANNER [ABS_PREVIOUS_SCANNER]")
	}
	for i, path := range args {
		real, err := filepath.EvalSymlinks(path)
		if err != nil || !filepath.IsAbs(path) || real != path {
			return fmt.Errorf("path %d", i+1)
		}
		info, err := os.Lstat(path)
		if err != nil || (i == 0 && !info.IsDir()) || (i > 0 && !info.Mode().IsRegular()) {
			return fmt.Errorf("path %d", i+1)
		}
	}
	db, err := load(args[0])
	if err != nil {
		return err
	}
	probe, scanners := args[1], args[2:]
	table := classify(db.props)
	want, counts := positionsTSV(table)
	if counts != (coverage{122, 1112064, 1112062}) || !check(probe, want, 0, "positions") {
		return errors.New("positions")
	}
	fmt.Printf("PASS pinned=%d positions=%d content_scalars=%d name_scalars=%d rows=%d sha256=%x\n",
		len(sources), utf8.MaxRune+1, counts.content, counts.name, counts.rows, sha256.Sum256(want))

	singles := 0
	for text := range db.ordinary {
		if db.emoji[text] {
			return errors.New("overlapping emoji classes")
		}
		if utf8.RuneCountInString(text) == 1 {
			singles++
		}
	}
	if singles != 1202 {
		return errors.New("single emoji count")
	}

	for _, suite := range []struct {
		label        string
		members      set
		count, width int
	}{
		{"pairs", db.pairs, 31821, 48},
		{"emoji", db.emoji, 1836, 16},
		{"ordinary", db.ordinary, 2136, 96},
	} {
		rows, err := examples(suite.members, table)
		if err != nil || len(rows) != suite.count {
			return fmt.Errorf("%s membership", suite.label)
		}
		for i, ex := range rows {
			if (len(ex.groups) == 0) != (suite.label == "ordinary") {
				return fmt.Errorf("%s groups %d", suite.label, i+1)
			}
			if suite.label == "pairs" && (len(ex.groups) != 1 || ex.groups[0].kind != variation || ex.groups[0].column != 2) {
				return fmt.Errorf("pair %d", i+1)
			}
		}
		if suite.label != "ordinary" {
			tsv := sequenceTSV(rows)
			if !check(probe, tsv, 0, suite.label) {
				return fmt.Errorf("%s observation", suite.label)
			}
			fmt.Printf("PASS observe=%s rows=%d scopes=2 sha256=%x\n", suite.label, len(rows), sha256.Sum256(tsv))
		}
		batches := 0
		for batch := range slices.Chunk(rows, suite.width) {
			batches++
			if err := checkBatch(batch, scanners); err != nil {
				return fmt.Errorf("%s batch %d: %w", suite.label, batches, err)
			}
		}
		fmt.Printf("PASS real_cli=%s examples=%d batches=%d scopes=2 scanners=%d exact_json_and_exit=true\n",
			suite.label, len(rows), batches, len(scanners))
	}
	fmt.Printf("PASS registered_pairs=%d emoji_total=%d emoji_single=%d\n", len(db.pairs), len(db.emoji)+len(db.ordinary), singles)
	return nil
}
