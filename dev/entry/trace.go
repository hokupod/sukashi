//go:build linux && (amd64 || arm64) && !android

package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

var writeOpen = regexp.MustCompile(`\bO_(WRONLY|RDWR|TRUNC|CREAT|APPEND|TMPFILE)\b`)

type events struct{ execs, descents, writes int }

func (e *events) read(line string, wrapper bool) {
	name, _, ok := strings.Cut(line, "(")
	if !ok {
		return
	}
	require(name != "connect" && !strings.Contains(line, "AF_INET"), "trace-network")
	if name == "execve" || name == "execveat" {
		e.execs++
	}
	if wrapper {
		return
	}
	require(!writeOpen.MatchString(line), "trace-write-open")
	switch name {
	case "socket", "socketpair", "bind", "accept", "listen", "sendto", "sendmsg", "fork", "vfork",
		"unlink", "unlinkat", "rename", "renameat", "renameat2", "chmod", "fchmod", "fchmodat", "mkdir", "mkdirat",
		"rmdir", "symlink", "symlinkat", "chown", "fchown", "truncate", "ftruncate", "link", "linkat":
		require(false, "trace-unexpected-operation")
	case "clone", "clone3":
		require(strings.Contains(line, "CLONE_THREAD"), "trace-non-thread")
	case "write", "writev", "pwrite64":
		require(strings.HasPrefix(line, "write(1,"), "trace-output")
		e.writes++
	case "openat2":
		for _, f := range []string{"O_NOFOLLOW", "O_PATH", "RESOLVE_NO_SYMLINKS", "RESOLVE_NO_MAGICLINKS"} {
			require(strings.Contains(line, f), "trace-pinning")
		}
		if !strings.HasPrefix(line, "openat2(AT_FDCWD,") {
			require(strings.Contains(line, "RESOLVE_NO_XDEV") && strings.Contains(line, "RESOLVE_BENEATH"), "trace-resolution")
			e.descents++
		}
	}
}

func (l launcher) trace(label, root string, turn exchange, code int, rpc bool) {
	wrapper := l.name != "native"
	filter := "%network,execve,execveat"
	if !wrapper {
		filter += ",%file,clone,clone3,fork,vfork,write,writev,pwrite64,fchmod,fchown,ftruncate"
	}
	dir := temporary()
	defer os.RemoveAll(dir)
	prefix := filepath.Join(dir, "log")
	tracer := launcher{"trace-" + l.name, append([]string{"/usr/bin/strace", "-ff", "-qq", "-s", "300", "-e", "trace=" + filter, "-o", prefix}, l.command...)}
	args := []string{"--", root}
	if rpc {
		args = append([]string{"mcp"}, args...)
	}
	tracer.run(label, args, code, []exchange{turn}, "")
	files, err := os.ReadDir(dir)
	require(err == nil && len(files) > 0, "trace-logs")
	var e events
	for _, file := range files {
		require(file.Type().IsRegular() && strings.HasPrefix(file.Name(), "log."), "trace-name")
		f, err := os.Open(filepath.Join(dir, file.Name()))
		require(err == nil, "trace-file")
		in := bufio.NewScanner(f)
		for in.Scan() {
			e.read(in.Text(), wrapper)
		}
		require(f.Close() == nil && in.Err() == nil, "trace-read")
	}
	if wrapper {
		require(e.execs >= 2, "trace-wrapper")
		fmt.Printf("PASS trace=%s execve_calls=%d inet_or_connect=0\n", l.name, e.execs)
		return
	}
	require(e.execs == 1 && e.writes > 0 && e.descents > 0, "trace-observations")
	if rpc {
		require(e.descents == 2, "trace-single-file-scan")
	}
	fmt.Printf("PASS trace=%s exit=%d exec_after_start=0 non_thread_forks=0 socket_or_connect=0 write_opens=0 stdout_only=true child_pins=%d\n", label, code, e.descents)
}

func (s *suite) traces(work string) {
	tree := directory(work, "audit")
	write(tree+"/ordinary", "ordinary")
	clean := outcome{0, 2, 1, nil}
	for _, l := range s.launchers {
		if l.name != "previous" {
			l.trace("clean", tree, exchange{"", clean.render("")}, 0, false)
		}
	}
	native := s.launchers[0]
	var calls exchange
	for i := range 3 {
		calls.send += request(i, "tools/call", `{`+toolName+`,"arguments":{},"_meta":{`+meta+`}}`)
		calls.want += reply(i, result(current, "clean", 0, 0, 0, 0, 0))
	}
	native.trace("mcp-three-calls", tree, calls, 0, true)
	write(tree+"/ordinary", "\u3000")
	found := outcome{1, 2, 1, []row{{2, "content", "space", "context", 1, 0, 1, 1}}}
	native.trace("finding", tree, exchange{"", found.render("")}, 1, false)
	require(os.Symlink("ordinary", tree+"/reference") == nil && syscall.Mkfifo(tree+"/stream", 0600) == nil, "trace-fixtures")
	partial := outcome{2, 4, 1, append(found.rows, row{3, "entry", "link", "incomplete", 1, 0, 0, 0}, row{4, "entry", "special", "incomplete", 1, 0, 0, 0})}
	native.trace("partial", tree, exchange{"", partial.render("")}, 2, false)
}
