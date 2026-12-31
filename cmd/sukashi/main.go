// Command sukashi reads one explicit source root or a bounded archive list.
package main

import (
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/hokupod/sukashi/internal/artifact"
	"github.com/hokupod/sukashi/internal/mcp"
	"github.com/hokupod/sukashi/internal/scan"
	"github.com/hokupod/sukashi/packagewire"
	"github.com/hokupod/sukashi/report"
)

func render(args []string) (data []byte, code int) {
	packages := len(args) > 0 && args[0] == "package"
	// Never serialize a panic value or runtime error derived from the target.
	defer func() {
		if recover() != nil {
			if packages {
				data, code = packagewire.Encode(packagewire.Failure("internal"))
				return
			}
			data, _ = report.Encode(report.Failure("internal"))
			code = 2
		}
	}()
	if packages {
		return packagewire.Encode(artifact.Run(args[1:]))
	}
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

func serve(args []string, in io.Reader, out io.Writer) (code int) {
	defer func() {
		if recover() != nil {
			code = 2
		}
	}()
	if len(args) != 2 || args[0] != "--" {
		return 2
	}
	return mcp.Serve(in, out, scan.Scan(args[1]).Report)
}

func main() {
	signal.Ignore(syscall.SIGPIPE)
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(serve(os.Args[2:], os.Stdin, os.Stdout))
	}
	os.Exit(run(os.Args[1:], os.Stdout))
}
