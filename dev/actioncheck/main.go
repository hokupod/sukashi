// Command actioncheck checks the successful scanner's captured stdout.
// A nonzero scanner status or stderr must already have stopped the host.
package main

import (
	"io"
	"os"

	"github.com/hokupod/sukashi/packagewire"
	"github.com/hokupod/sukashi/report"
)

func accept(mode string, input io.Reader) bool {
	raw, err := io.ReadAll(io.LimitReader(input, report.MaxJSON+1))
	if err != nil || len(raw) > report.MaxJSON {
		return false
	}
	if mode == "source" {
		r, err := report.Check(raw, 0)
		return err == nil && r.Status == report.Clean
	}
	r, err := packagewire.Check(raw, 0)
	return err == nil && r.Mode == mode && len(r.Items) == 1 && r.Status == report.Clean
}

func main() {
	if len(os.Args) != 2 || !accept(os.Args[1], os.Stdin) {
		os.Exit(2)
	}
}
