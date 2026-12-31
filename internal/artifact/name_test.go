package artifact

import (
	"strings"
	"testing"

	"github.com/hokupod/sukashi/internal/container"
)

func TestNames(t *testing.T) {
	for _, x := range []string{"", "/", "/root", "a//b", "a/./b", "..", ".", "./", "c:/note", "a\\b", "a:b", "con", "LPT1.txt", "aux .txt", "name.", "test ", "\t", "か\u3099"} {
		if (names{}).add(x, false) == container.OK {
			t.Fatalf("accepted case %d", len(x))
		}
	}
	for _, x := range []string{"a.txt", ".dot", "日本/が.txt", "ケース/文字.md", "Visible directions.txt", strings.Repeat("a/", 31) + "b", strings.Repeat("a", 255)} {
		if (names{}).add(x, false) != container.OK {
			t.Fatal("benign path")
		}
	}
	for _, x := range []string{strings.Repeat("a/", 32) + "b", strings.Repeat("a", 256)} {
		if (names{}).add(x, false) != container.Limit {
			t.Fatal("path limit")
		}
	}
	n := names{}
	if n.add("Dir/File", false) != container.OK || n.add("Dir/", true) != container.OK || n.add("Dir/B", false) != container.OK {
		t.Fatal("parent order")
	}
	for _, x := range []string{"Dir", "Dir/", "Dir/File", "Dir/file", "dir/B", "DIR/C", "Dir/File/item"} {
		if n.add(x, strings.HasSuffix(x, "/")) != container.Duplicate {
			t.Fatal("conflict")
		}
	}
}
