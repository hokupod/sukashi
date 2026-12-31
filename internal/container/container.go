// Package container visits a narrow set of bounded, in-memory archives.
// It never extracts members or resolves their names on the host.
package container

const (
	MaxPacked  = 16 << 20
	MaxBytes   = 64 << 20
	MaxFile    = 4 << 20
	MaxMembers = 2048
	MaxPath    = 255
)

type Problem string

const (
	OK          Problem = ""
	Malformed   Problem = "malformed"
	Unsupported Problem = "unsupported"
	Limit       Problem = "limit"
	Special     Problem = "special"
	BadPath     Problem = "path"
	Duplicate   Problem = "duplicate"
	Metadata    Problem = "metadata"
)

type Budget struct {
	Members int
	Bytes   int
}

// Reserve charges declared sizes before any member is read. Failed scans
// keep their charges so a batch cannot spend the same budget twice.
func (b *Budget) Reserve(size int64) Problem {
	if size < 0 {
		return Malformed
	}
	if size > MaxFile || b.Members >= MaxMembers || int(size) > MaxBytes-b.Bytes {
		return Limit
	}
	b.Members++
	b.Bytes += int(size)
	return OK
}

// A visitor only owns the data until it returns. Directory names may end
// with one slash. Names and payloads are never suitable for diagnostics.
type Visit func(name string, directory bool, data []byte) Problem
