// Command veilscope scans exactly one trusted, explicit root, read-only.
package main

import (
	"io"
	"os"
	"os/signal"
	"syscall"

	"example.invalid/veilscope/internal/scan"
	"example.invalid/veilscope/report"
)

func render(args []string) (data []byte, code int) {
	// Never serialize a panic value or runtime error derived from the target.
	defer func() {
		if recover() != nil {
			data, _ = report.Encode(report.Failure("internal"))
			code = 2
		}
	}()
	human := len(args) == 3 && args[0] == "--human"
	if human {
		args = args[1:]
	}
	var result scan.Result
	if len(args) != 2 || args[0] != "--" {
		result = scan.Failure("usage")
	} else {
		result = scan.Scan(args[1])
	}
	var err error
	if human {
		data, err = result.Human()
	} else {
		data, err = report.Encode(result.Report)
	}
	if err != nil {
		data, _ = report.Encode(report.Failure("internal"))
		return data, 2
	}
	return data, result.Report.Exit()
}

func run(args []string, out io.Writer) int {
	data, code := render(args)
	if n, err := out.Write(data); err != nil || n != len(data) {
		return 2
	}
	return code
}

func main() {
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(run(os.Args[1:], os.Stdout))
}
