//go:build linux && (amd64 || arm64) && !android

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

func faults(work, bin string) {
	root := directory(work, "io")
	plain := root + "/plain"
	write(plain, "a")
	env := []string{"PATH=/usr/bin:/bin", "HOME=" + work, "TMPDIR=" + work, "LC_ALL=C.UTF-8"}
	for _, rpc := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		args := []string{"--", plain}
		if rpc {
			args = append([]string{"mcp"}, args...)
		}
		cmd := exec.CommandContext(ctx, bin, args...)
		var stderr stderrSink
		cmd.Dir, cmd.Env, cmd.Stderr = work, env, &stderr
		if rpc {
			cmd.Stdin = strings.NewReader(request(1, "ping", ""))
		}
		r, w, err := os.Pipe()
		require(err == nil && r.Close() == nil, "broken-pipe-setup")
		cmd.Stdout = w
		err = cmd.Run()
		w.Close()
		cancel()
		require(err != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 2 && !stderr.seen, "broken-pipe")
	}

	// Only the scanner subprocess receives this low descriptor limit.
	dir := root
	for range 23 {
		dir = directory(dir, "d")
	}
	write(dir+"/note", "ordinary")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/prlimit", "--nofile=16:16", "--", bin, "--", root)
	var stderr stderrSink
	cmd.Dir, cmd.Env, cmd.Stderr = work, env, &stderr
	out, err := cmd.StdoutPipe()
	require(err == nil && cmd.Start() == nil, "fd-start")
	buf, readErr := io.ReadAll(io.LimitReader(out, 32769))
	out.Close()
	err = cmd.Wait()
	require(readErr == nil && ctx.Err() == nil && err != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 2 && !stderr.seen && len(buf) <= 32768, "fd-exit")
	var report struct {
		Entries, Files, Issues int
		Status                 string
		Records                []struct {
			ID   int
			Kind string
		}
	}
	require(json.Unmarshal(buf, &report) == nil && report.Status == "incomplete" && report.Files == 1 && report.Issues == 1 &&
		report.Entries >= 3 && report.Entries <= 26 && len(report.Records) == 1, "fd-status")
	r := report.Records[0]
	require(r.ID >= 2 && r.ID < report.Entries && (r.Kind == "unavailable" || r.Kind == "changed" || r.Kind == "directory_error"), "fd-kind")
	require(string(buf) == issue(report.Entries, 1, r.ID, r.Kind).render(""), "fd-bytes")
	fmt.Println("PASS broken_stdout=cli,mcp exit=2 stderr=empty fd_limit=16 readable_sibling=1 status=incomplete")
}
