//go:build linux && (amd64 || arm64) && !android

package scan

import (
	"os"
	"strconv"
	"syscall"
	"unsafe"
)

// Linux UAPI, <linux/openat2.h>. Restricted to the two architectures where
// these constants/layouts have been checked. No fallback to a path-based open.
const (
	openat2Number  = 437
	cwd            = -100
	oPath          = 0x200000
	noXDev         = 0x01
	noMagic        = 0x02
	noSymlinks     = 0x04
	beneath        = 0x08
	procSuperMagic = 0x9fa0
)

type how struct{ flags, mode, resolve uint64 }

func pin(dir int, name string) (int, error) {
	p, err := syscall.BytePtrFromString(name)
	if err != nil {
		return -1, err
	}
	opts := how{flags: oPath | syscall.O_CLOEXEC | syscall.O_NOFOLLOW, resolve: noMagic | noSymlinks}
	if dir != cwd {
		opts.resolve |= beneath | noXDev
	}
	fd, _, e := syscall.Syscall6(openat2Number, uintptr(dir), uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&opts)), unsafe.Sizeof(opts), 0, 0)
	if e != 0 {
		return -1, e
	}
	return int(fd), nil
}

func localFS(fd int) bool {
	var info syscall.Statfs_t
	if syscall.Fstatfs(fd, &info) != nil {
		return false
	}
	switch uint64(info.Type) {
	case 0xef53, 0x01021994, 0x58465342, 0x9123683e, 0x794c7630: // ext*, tmpfs, XFS, Btrfs, overlay
		return true
	}
	return false
}

func selfDescriptors() (int, error) {
	fd, err := syscall.Open("/proc/self/fd", oPath|syscall.O_CLOEXEC|syscall.O_DIRECTORY, 0)
	if err != nil {
		return -1, err
	}
	var info syscall.Statfs_t
	if syscall.Fstatfs(fd, &info) != nil || info.Type != procSuperMagic {
		syscall.Close(fd)
		return -1, syscall.ENODEV
	}
	return fd, nil
}

func same(a, b *syscall.Stat_t) bool {
	return a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Nlink == b.Nlink && a.Size == b.Size && a.Mtim == b.Mtim && a.Ctim == b.Ctim
}

// Reopen the exact O_PATH-pinned inode only AFTER regular-file/directory
// classification. The sole intentional magic link is in the trusted kernel's
// /proc/self/fd, with a decimal descriptor generated entirely by this process.
func readable(proc, fd int, initial *syscall.Stat_t) (*os.File, string) {
	mode := initial.Mode & syscall.S_IFMT
	flags := syscall.O_RDONLY | syscall.O_CLOEXEC | syscall.O_NONBLOCK | syscall.O_NOCTTY
	switch mode {
	case syscall.S_IFDIR:
		flags |= syscall.O_DIRECTORY
	case syscall.S_IFREG:
		if initial.Nlink != 1 {
			return nil, "hardlink"
		}
	default:
		return nil, "special"
	}
	rd, err := syscall.Openat(proc, strconv.Itoa(fd), flags, 0)
	if err != nil {
		return nil, "unavailable"
	}
	var actual syscall.Stat_t
	if syscall.Fstat(rd, &actual) != nil || !same(&actual, initial) {
		syscall.Close(rd)
		return nil, "changed"
	}
	return os.NewFile(uintptr(rd), "input"), ""
}
