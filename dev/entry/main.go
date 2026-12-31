//go:build linux && (amd64 || arm64) && !android

// Command entry compares trusted, pre-verified sukashi builds on fresh fixtures.
// Only this development command launches processes. Never point it at a project.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type launcher struct {
	name    string
	command []string
}

type suite struct {
	launchers                   []launcher
	cliCases, maxJSON           int
	mcpCases, replies, maxReply int
}

type exchange struct {
	send, want string
}

type failure string

// Unwind through all cleanup handlers. Never include child bytes or OS errors.
func require(ok bool, label string) {
	if !ok {
		panic(failure(label))
	}
}

func main() {
	defer func() {
		if v := recover(); v != nil {
			label, ok := v.(failure)
			if !ok {
				label = "internal"
			}
			fmt.Fprintln(os.Stderr, "FAIL entry", label)
			os.Exit(1)
		}
	}()
	flags := flag.NewFlagSet("entry", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	src := flags.String("source", "", "trusted source directory")
	bin := flags.String("bin", "", "trusted scanner")
	prev := flags.String("previous", "", "trusted prior scanner")
	wheel := flags.String("wheel", "", "trusted wheel")
	uvx := flags.String("uvx", "", "trusted uvx")
	uv := flags.String("uv", "", "trusted uv")
	alias := flags.Bool("alias", false, "local hokupod-sukashi==0.2.0")
	audit := flags.Bool("audit-only", false, "observe local process effects and IO failures instead of the launch matrix")
	require(flags.Parse(os.Args[1:]) == nil && flags.NArg() == 0, "arguments")
	require(filepath.IsAbs(*src) && filepath.IsAbs(*bin) && (*prev == "" || filepath.IsAbs(*prev)), "paths")
	require((*wheel == "" && *uvx == "" && *uv == "" && !*alias) ||
		(filepath.IsAbs(*wheel) && filepath.IsAbs(*uvx) && filepath.IsAbs(*uv)), "wheel-arguments")

	// Freeze both public contracts independently of the scanner and its encoder.
	pinned(*src, "report/schema.json", "ad87a6fbfa0f3ede2fdc53ceafde13c577938eabb83e4a323f0bfbd639aaa9a3")
	tool := pinned(*src, "internal/mcp/tool.json", "59ea940dfb73f75a3c599fe36088d2ab787e89aa9bd226d2a61f0505e471ac4e")
	var compact bytes.Buffer
	require(json.Compact(&compact, tool) == nil, "tool-contract")
	s := suite{launchers: []launcher{{"native", []string{*bin}}}}
	if *prev != "" {
		s.launchers = append(s.launchers, launcher{"previous", []string{*prev}})
	}
	dist := "none"
	if *wheel != "" {
		dist = verifyWheel(*src, *bin, *wheel, *alias)
		args := []string{"--offline", "--no-index", "--no-config", "--no-env-file", "--no-build",
			"--no-python-downloads", "--no-managed-python", "--no-cache", "--isolated", "--quiet",
			"--python", "/usr/bin/python3"}
		if *alias {
			args = append(args, "--find-links", filepath.Dir(*wheel), "--from", "hokupod-sukashi==0.2.0")
		} else {
			args = append(args, "--from", *wheel)
		}
		args = append(args, "sukashi")
		s.launchers = append(s.launchers,
			launcher{"uvx", append([]string{*uvx}, args...)},
			launcher{"uv-tool-run", append([]string{*uv, "tool", "run"}, args...)})
	}
	work := temporary()
	defer os.RemoveAll(work)
	if *audit {
		require(*prev == "", "audit-current-only")
		faults(work, *bin)
		s.traces(work)
		return
	}
	s.cli(work)
	s.mcp(work, compact.String())
	n := len(s.launchers)
	fmt.Printf("PASS entry distribution=%s previous=%t launchers=%d runs=%d\n", dist, *prev != "", n, n*(s.cliCases+s.mcpCases))
	fmt.Printf("PASS cli cases=%d runs=%d max-json-bytes=%d\n", s.cliCases, n*s.cliCases, s.maxJSON)
	fmt.Printf("PASS mcp cases=%d runs=%d replies-per-launcher=%d max-reply-bytes=%d\n", s.mcpCases, n*s.mcpCases, s.replies, s.maxReply)
}

func pinned(src, name, digest string) []byte {
	b, err := os.ReadFile(filepath.Join(src, name))
	require(err == nil && fmt.Sprintf("%x", sha256.Sum256(b)) == digest, "contract")
	return b
}

func temporary() string {
	p, err := os.MkdirTemp("", "sukashi-entry-")
	require(err == nil && filepath.IsAbs(p), "workspace")
	return p
}

type stderrSink struct{ seen bool }

func (s *stderrSink) Write(p []byte) (int, error) {
	if len(p) > 0 {
		s.seen = true
	}
	return len(p), nil
}

// A multi-turn session waits for each exact reply before sending the next
// request. The first reply establishes the snapshot before the fixture changes.
func (l launcher) run(label string, args []string, code int, turns []exchange, frozen string) {
	tag := label + " " + l.name + " "
	work := temporary()
	defer os.RemoveAll(work)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, l.command[0], append(l.command[1:], args...)...)
	cmd.Dir = work
	cmd.Env = []string{"PATH=/usr/bin:/bin", "LC_ALL=C.UTF-8", "HOME=" + work, "TMPDIR=" + work}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	var stderr stderrSink
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	require(err == nil, tag+"stdout-pipe")
	var in io.WriteCloser
	if frozen == "" {
		cmd.Stdin = strings.NewReader(turns[0].send)
	} else {
		in, err = cmd.StdinPipe()
		require(err == nil, tag+"stdin-pipe")
	}
	require(cmd.Start() == nil, tag+"start")
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Cancel()
			cmd.Wait()
		}
	}()
	for i, turn := range turns {
		if in != nil {
			n, err := io.WriteString(in, turn.send)
			require(err == nil && n == len(turn.send), tag+"write")
		}
		// Exact finite expectations bound reads and reject duplicate fields,
		// extra fields, alternative escapes, and trailing replies at every level.
		got := make([]byte, len(turn.want))
		_, err := io.ReadFull(out, got)
		require(err == nil && string(got) == turn.want, fmt.Sprintf("%sstdout-%d", tag, i))
		if i == 0 && in != nil {
			write(frozen, "")
		}
	}
	if in != nil {
		require(in.Close() == nil, tag+"stdin-close")
	}
	var extra [1]byte
	n, err := out.Read(extra[:])
	require(n == 0 && err == io.EOF, tag+"trailing")
	err = cmd.Wait()
	require(ctx.Err() == nil && !stderr.seen && cmd.ProcessState.ExitCode() == code &&
		(code != 0 || err == nil), tag+"exit-or-stderr")
}
