//go:build linux && (amd64 || arm64) && !android

package main

import "testing"

func TestTraceChecks(t *testing.T) {
	var good events
	for _, line := range []string{
		"execve(...)",
		"openat2(AT_FDCWD, ..., O_NOFOLLOW|O_PATH, RESOLVE_NO_SYMLINKS|RESOLVE_NO_MAGICLINKS)",
		"openat2(8, ..., O_NOFOLLOW|O_PATH, RESOLVE_NO_SYMLINKS|RESOLVE_NO_MAGICLINKS|RESOLVE_NO_XDEV|RESOLVE_BENEATH)",
		"clone(flags=CLONE_THREAD)", "write(1, ...)",
	} {
		good.read(line, false)
	}
	if good != (events{1, 1, 1}) {
		t.Fatal("missing event")
	}
	for i, line := range []string{"openat(..., O_WRONLY)", "socket(AF_INET, ...)", "fork()", "clone3(flags=0)", "openat2(9, ...)", "write(2, ...)", "connect(...)"} {
		func() {
			defer func() {
				if _, ok := recover().(failure); !ok {
					t.Fatalf("did not reject trace %d", i)
				}
			}()
			good.read(line, false)
		}()
	}
}
