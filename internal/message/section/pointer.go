package section

import (
	"encoding/binary"
	"fmt"
)

// pointerHeader is the size in bytes of a pointer section before its
// counted string.
const pointerHeader = 8

// Pointer is a pointer section: what MESSAGE/FILE_NAME writes in place of a
// message section (MESSAGE-FORMAT.md, section 3). It holds no messages. It
// names the message file that has them, which lets the texts be changed
// without linking the program again.
type Pointer struct {
	// File is the file specification as /FILE_NAME gave it. A name with no
	// device or directory is looked for in SYS$MESSAGE.
	File string
}

// Bytes writes the pointer section.
func (p Pointer) Bytes() ([]byte, error) {
	if len(p.File) > 255 {
		return nil, fmt.Errorf("%w: the file specification is %d bytes", ErrEncode, len(p.File))
	}

	b := make([]byte, pointerHeader+1+len(p.File))
	b[0] = KindPointer
	binary.LittleEndian.PutUint16(b[2:], Mark)
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)))
	b[pointerHeader] = byte(len(p.File))
	copy(b[pointerHeader+1:], p.File)

	return b, nil
}

// ParsePointer reads the pointer section that starts at b's first byte.
// Bytes after the section's own size are ignored.
func ParsePointer(b []byte) (Pointer, error) {
	kind, err := Kind(b)
	if err != nil {
		return Pointer{}, err
	}

	if kind != KindPointer {
		return Pointer{}, fmt.Errorf("%w: messages, not a pointer section", ErrFormat)
	}

	size := binary.LittleEndian.Uint32(b[4:])
	if size < pointerHeader+1 || uint64(size) > uint64(len(b)) {
		return Pointer{}, fmt.Errorf("%w: pointer section of size %d in %d bytes", ErrFormat, size, len(b))
	}

	file, _, ok := counted(b[pointerHeader:size])
	if !ok {
		return Pointer{}, fmt.Errorf("%w: pointer section: its file specification", ErrFormat)
	}

	return Pointer{File: file}, nil
}
