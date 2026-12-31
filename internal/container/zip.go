package container

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/crc32"
	"io"
	"math"
	"unicode/utf8"
)

const (
	zipDescriptor = 1 << 3
	zipUTF8       = 1 << 11
)

type zipEnd struct {
	Signature              uint32
	Disk, IndexDisk        uint16
	DiskCount, Count       uint16
	IndexSize, IndexOffset uint32
	Comment                uint16
}

type zipSizes struct {
	CRC, Packed, Size uint32
}

type zipHeader struct {
	Version, Flags, Method uint16
	Time, Date             uint16
	Sizes                  zipSizes
	NameLen, ExtraLen      uint16
}

type zipCentral struct {
	Signature               uint32
	Creator                 uint16
	Header                  zipHeader
	Comment, Disk, Internal uint16
	External, Offset        uint32
}

// ZIP walks a contiguous ZIP32 archive in storage order. Every local record
// must match the next central record and consume exactly its own bytes.
func ZIP(raw []byte, b *Budget, visit Visit) Problem {
	if len(raw) > MaxPacked {
		return Limit
	}
	var end zipEnd
	offset := len(raw) - binary.Size(end)
	if offset < 0 {
		return Malformed
	}
	if _, err := binary.Decode(raw[offset:], binary.LittleEndian, &end); err != nil || end.Signature != 0x06054b50 {
		return Malformed
	}
	if end.Disk != 0 || end.IndexDisk != 0 || end.Comment != 0 ||
		end.Count == math.MaxUint16 || end.IndexSize == math.MaxUint32 || end.IndexOffset == math.MaxUint32 {
		return Unsupported
	}
	if end.Count == 0 || end.DiskCount != end.Count || uint64(end.IndexOffset)+uint64(end.IndexSize) != uint64(offset) {
		return Malformed
	}
	if int(end.Count) > MaxMembers-b.Members {
		return Limit
	}

	body := bytes.NewBuffer(raw[:end.IndexOffset])
	index := bytes.NewBuffer(raw[end.IndexOffset:offset])
	for range end.Count {
		var entry zipCentral
		if err := binary.Read(index, binary.LittleEndian, &entry); err != nil || entry.Signature != 0x02014b50 {
			return Malformed
		}
		if entry.Offset != end.IndexOffset-uint32(body.Len()) {
			return Malformed
		}
		if p := entry.read(index, body, b, visit); p != OK {
			return p
		}
	}
	if index.Len() != 0 || body.Len() != 0 {
		return Malformed
	}
	return OK
}

func (c zipCentral) read(index, body *bytes.Buffer, b *Budget, visit Visit) Problem {
	h := c.Header
	if c.Comment != 0 || c.Disk != 0 || c.Internal&^1 != 0 ||
		h.Sizes.Packed == math.MaxUint32 || h.Sizes.Size == math.MaxUint32 {
		return Unsupported
	}
	if h.NameLen == 0 {
		return BadPath
	}
	if h.NameLen > MaxPath {
		return Limit
	}
	if index.Len() < int(h.NameLen)+int(h.ExtraLen) {
		return Malformed
	}
	name := index.Next(int(h.NameLen))
	if !utf8.Valid(name) || h.Flags&zipUTF8 == 0 && utf8.RuneCount(name) != len(name) {
		return Unsupported
	}
	extra := index.Next(int(h.ExtraLen))
	if len(extra) != 0 && (len(extra) != 9 || string(extra[:5]) != "UT\x05\x00\x01") {
		return Unsupported
	}
	directory := name[len(name)-1] == '/'
	if p := c.checkMode(directory); p != OK {
		return p
	}
	if p := h.checkCompression(); p != OK {
		return p
	}

	var local struct {
		Signature uint32
		Header    zipHeader
	}
	want := h
	if h.Flags&zipDescriptor != 0 {
		want.Sizes = zipSizes{}
	}
	if err := binary.Read(body, binary.LittleEndian, &local); err != nil ||
		local.Signature != 0x04034b50 || local.Header != want ||
		!bytes.Equal(body.Next(len(name)), name) || !bytes.Equal(body.Next(len(extra)), extra) {
		return Malformed
	}
	if p := b.Reserve(int64(h.Sizes.Size)); p != OK {
		return p
	}
	payload, p := h.content(body)
	if p != OK {
		return p
	}
	return visit(string(name), directory, payload[:len(payload):len(payload)])
}

func (h zipHeader) checkCompression() Problem {
	if h.Version != 10 && h.Version != 20 {
		return Unsupported
	}
	flags := uint16(zipUTF8 | zipDescriptor)
	switch h.Method {
	case zip.Store:
		if h.Sizes.Size != h.Sizes.Packed {
			return Malformed
		}
	case zip.Deflate:
		flags |= 6 // DEFLATE compression level
		if h.Version != 20 {
			return Unsupported
		}
	default:
		return Unsupported
	}
	if h.Flags&^flags != 0 {
		return Unsupported
	}
	return OK
}

func (h zipHeader) content(body *bytes.Buffer) ([]byte, Problem) {
	if h.Sizes.Packed > uint32(body.Len()) {
		return nil, Malformed
	}
	payload := body.Next(int(h.Sizes.Packed))
	if h.Flags&zipDescriptor != 0 {
		if bytes.HasPrefix(body.Bytes(), []byte("PK\x07\x08")) {
			body.Next(4)
		}
		var desc zipSizes
		if err := binary.Read(body, binary.LittleEndian, &desc); err != nil || desc != h.Sizes {
			return nil, Malformed
		}
	}
	if h.Method == zip.Deflate {
		stream := bytes.NewReader(payload)
		r := flate.NewReader(stream)
		data, err := io.ReadAll(io.LimitReader(r, int64(h.Sizes.Size)+1))
		if r.Close() != nil || err != nil || stream.Len() != 0 || len(data) != int(h.Sizes.Size) {
			return nil, Malformed
		}
		payload = data
	}
	if crc32.ChecksumIEEE(payload) != h.Sizes.CRC {
		return nil, Malformed
	}
	return payload, OK
}

func (c zipCentral) checkMode(directory bool) Problem {
	switch c.Creator >> 8 {
	case 0, 3, 10, 14, 19: // FAT, Unix, NTFS, VFAT, macOS
	default:
		return Unsupported
	}
	dos := uint16(c.External)
	unix := c.External >> 16
	if dos&^0x31 != 0 || dos&0x10 != 0 && !directory || unix&07000 != 0 {
		return Special
	}
	kind := unix & 0170000
	if directory {
		if kind != 0 && kind != 0040000 {
			return Special
		}
		if c.Header.Method != zip.Store || c.Header.Sizes != (zipSizes{}) || c.Header.Flags&zipDescriptor != 0 {
			return Malformed
		}
	} else if kind != 0 && kind != 0100000 {
		return Special
	}
	return OK
}
