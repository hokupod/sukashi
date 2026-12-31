package container

import (
	"bytes"
	"compress/gzip"
	"io"
)

const tarBlock = 512

type ustarMember struct {
	name string
	dir  bool
	size int64
}

// TGZ accepts one gzip stream containing plain USTAR files and directories.
// Visits are provisional until the final gzip checksum and EOF are verified.
func TGZ(raw []byte, b *Budget, visit Visit) Problem {
	if len(raw) > MaxPacked {
		return Limit
	}
	if len(raw) < 10 || raw[3]&0xe0 != 0 { // Reserved gzip flags.
		return Malformed
	}
	src := bytes.NewReader(raw)
	z, err := gzip.NewReader(src)
	if err != nil {
		return Malformed
	}
	defer z.Close()
	z.Multistream(false)
	if raw[3]&0x04 != 0 { // Unrecognized gzip extra fields.
		return Unsupported
	}

	var block [tarBlock]byte
	for {
		if _, err := io.ReadFull(z, block[:]); err != nil {
			return Malformed
		}
		if block == ([tarBlock]byte{}) {
			// A second end block is mandatory. Allow up to 19 more
			// zero blocks for writers that pad to 10 KiB records.
			const maxTail = 20 * tarBlock
			tail, err := io.ReadAll(io.LimitReader(z, maxTail+1))
			if len(tail) > maxTail {
				return Limit
			}
			if err != nil || src.Len() != 0 || len(tail) < tarBlock || len(tail)%tarBlock != 0 || !tarZero(tail) {
				return Malformed
			}
			return OK
		}

		m, p := readUSTAR(&block)
		if p != OK {
			return p
		}
		if p = b.Reserve(m.size); p != OK {
			return p
		}
		size := int(m.size)
		padded := (size + tarBlock - 1) / tarBlock * tarBlock
		data := make([]byte, padded)
		if _, err := io.ReadFull(z, data); err != nil || !tarZero(data[size:]) {
			return Malformed
		}
		if p := visit(m.name, m.dir, data[:size:size]); p != OK {
			return p
		}
	}
}

// archive/tar.Reader.Next applies some PAX and GNU records before returning
// a header. Check each physical header here so unsupported records stop us.
func readUSTAR(h *[tarBlock]byte) (ustarMember, Problem) {
	var m ustarMember
	sum := int64(8 * ' ')
	for i, c := range h {
		if i < 148 || i >= 156 {
			sum += int64(c)
		}
	}
	if tarOctal(h[148:156]) != sum {
		return m, Malformed
	}
	if string(h[257:263]) != "ustar\x00" || string(h[263:265]) != "00" {
		return m, Unsupported
	}
	switch h[156] {
	case '0', 0: // Regular file.
	case '5': // Directory.
		m.dir = true
	case '1', '2', '3', '4', '6': // Links, devices, FIFO.
		return m, Special
	default:
		return m, Unsupported
	}

	m.size = tarOctal(h[124:136])
	mode := tarOctal(h[100:108])
	if m.size < 0 || (m.dir && m.size != 0) || mode < 0 {
		return m, Malformed
	}
	if mode > 0777 || !tarZero(h[157:257]) || !tarZero(h[500:512]) {
		return m, Special
	}
	for _, f := range [][]byte{h[108:116], h[116:124], h[136:148]} {
		if !tarZero(f) && tarOctal(f) < 0 {
			return m, Malformed
		}
	}
	for _, f := range [][]byte{h[329:337], h[337:345]} {
		if !tarZero(f) && tarOctal(f) != 0 {
			return m, Special
		}
	}
	for _, f := range [][]byte{h[:100], h[265:297], h[297:329], h[345:500]} {
		if bytes.IndexByte(bytes.TrimRight(f, "\x00"), 0) >= 0 {
			return m, Malformed
		}
	}
	m.name = string(bytes.TrimRight(h[:100], "\x00"))
	if m.name == "" {
		return m, BadPath
	}
	if prefix := bytes.TrimRight(h[345:500], "\x00"); len(prefix) != 0 {
		m.name = string(prefix) + "/" + m.name
	}
	return m, OK
}

func tarZero(p []byte) bool {
	return len(bytes.TrimRight(p, "\x00")) == 0
}

// USTAR numeric fields occupy at most 12 bytes. Reject base-256 extensions.
func tarOctal(p []byte) int64 {
	if end := p[len(p)-1]; end != 0 && end != ' ' {
		return -1
	}
	p = bytes.TrimRight(bytes.TrimLeft(p, " "), " \x00")
	if len(p) == 0 {
		return -1
	}
	var n int64
	for _, c := range p {
		if c < '0' || c > '7' {
			return -1
		}
		n = n*8 + int64(c-'0')
	}
	return n
}
