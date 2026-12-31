//go:build linux && (amd64 || arm64) && !android

package scan

import (
	"io"
	"syscall"
)

func stillBound(dir int, name string, fd int, initial *syscall.Stat_t) (match, closed bool) {
	var after syscall.Stat_t
	if syscall.Fstat(fd, &after) != nil || !same(initial, &after) {
		return false, true
	}
	other, err := pin(dir, name)
	if err != nil {
		return false, true
	}
	match = syscall.Fstat(other, &after) == nil && same(initial, &after)
	return match, syscall.Close(other) == nil
}

func platformRead(name string, limit int) (data []byte, reason string) {
	closeFD := func(fd int) {
		if syscall.Close(fd) != nil {
			data, reason = nil, "input"
		}
	}
	fd, err := pin(cwd, name)
	if err != nil {
		return nil, "input"
	}
	defer closeFD(fd)
	var st syscall.Stat_t
	if syscall.Fstat(fd, &st) != nil || st.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		st.Nlink != 1 || st.Size < 0 || !localFS(fd) {
		return nil, "input"
	}
	if st.Size > int64(limit) {
		return nil, "limit"
	}
	proc, err := selfDescriptors()
	if err != nil {
		return nil, "input"
	}
	defer closeFD(proc)
	f, why := readable(proc, fd, &st)
	if why != "" {
		return nil, "input"
	}
	buf := make([]byte, int(st.Size))
	_, err = io.ReadFull(f, buf)
	if f.Close() != nil || err != nil {
		return nil, "input"
	}
	match, closed := stillBound(cwd, name, fd, &st)
	if !match || !closed {
		return nil, "input"
	}
	return buf, ""
}
