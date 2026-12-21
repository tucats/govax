package hfs

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
)

// Mode is what an open does with a file.
type Mode int

// The modes (HFS$K_READ, ...).
const (
	// ModeRead reads a file that exists.
	ModeRead Mode = iota + 1

	// ModeWrite writes a file whole: a new one, or one that replaces the
	// file of that name when it is closed (Options.Direct: in place,
	// emptying it now).
	ModeWrite

	// ModeAppend writes after the end of a file, which is made if it
	// isn't there.
	ModeAppend

	// ModeUpdate reads and writes a file that exists, in place.
	ModeUpdate
)

// Options are an open's choices beyond its mode.
type Options struct {
	// New refuses ModeWrite a file that exists (RMS$_FEX).
	New bool

	// Direct makes ModeWrite write in place, the file emptied at the
	// open, rather than replacing it at the close.
	Direct bool

	// Share is the operations others may do while the file is open; with
	// ShareGiven false, DefaultSharing's.
	Share      Ops
	ShareGiven bool

	// Counted makes the record routines read and write govax's counted
	// records (the layout host object files and libraries have) rather
	// than text lines.
	Counted bool
}

// BlockSize is a virtual block's size, as RMS's block I/O counts them.
const BlockSize = 512

// endOfBlock is a counted record's length word that says "the rest of
// this block is empty" (internal/obj's varfile.go).
const endOfBlock = 0xFFFF

// lineEnd ends each line written to a host text file as the host's own
// text files end them: CR LF on Windows, LF elsewhere. A CR before an LF
// is dropped when a line is read, so either reads back the same.
var lineEnd = func() []byte {
	if runtime.GOOS == "windows" {
		return []byte("\r\n")
	}

	return []byte("\n")
}()

// backing is what a File reads and writes: the host file, or (for a file
// Fallback found) the bytes of one of govax's own files.
type backing interface {
	io.ReaderAt
	Size() (int64, error)
}

// osBacking is a host file as a backing.
type osBacking struct{ f *os.File }

func (b osBacking) ReadAt(p []byte, off int64) (int, error) { return b.f.ReadAt(p, off) }

func (b osBacking) Size() (int64, error) {
	info, err := b.f.Stat()
	if err != nil {
		return 0, err
	}

	return info.Size(), nil
}

// memBacking is a fallback file's bytes as a backing.
type memBacking struct{ r *bytes.Reader }

func (b memBacking) ReadAt(p []byte, off int64) (int, error) { return b.r.ReadAt(p, off) }

func (b memBacking) Size() (int64, error) { return b.r.Size(), nil }

// File is a host file open through this package. Its position is a byte
// offset, shared by every way of reading and writing it: a record read
// leaves it after the record's terminator, a byte or block read or write
// after the last byte. Its methods return *Error.
type File struct {
	path    string // the host path the caller named (the target, while replacing)
	mode    Mode
	opts    Options
	f       *os.File // the file written or read; nil for a fallback file
	data    backing
	temp    string // the temporary file's path, while ModeWrite replaces
	claim   *Claim
	pos     int64
	records *bufio.Reader // a record reader positioned at recPos, nil for none
	recPos  int64
	closed  bool
}

// Open opens the host file at path in mode. The privilege gate is asked
// first; then the claim among the file's openers (a conflict is RMS$_FLK,
// the file untouched); then the host's open.
func (c *Context) Open(path string, mode Mode, opts Options) (*File, error) {
	path, err := c.use("open", path)
	if err != nil {
		return nil, err
	}

	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return nil, fail("open", path, StatusIsDir)
	}

	if mode == ModeWrite && opts.New {
		if _, err := os.Lstat(path); err == nil {
			return nil, fail("open", path, StatusFEX)
		}
	}

	access := map[Mode]Ops{ModeRead: OpGet, ModeWrite: OpPut, ModeAppend: OpPut, ModeUpdate: OpGet | OpPut | OpUpd}[mode]
	if access == 0 {
		return nil, fail("open", path, StatusIOP)
	}

	share := opts.Share
	if !opts.ShareGiven {
		share = DefaultSharing(access)
	}

	file := &File{path: path, mode: mode, opts: opts}

	// A file written whole replaces the old one at close: the old one
	// isn't touched, so its readers aren't in the way, and the new one is
	// nobody else's until then. Its claim is on the new file.
	if mode == ModeWrite && !opts.Direct {
		return c.openReplacing(file, access, share)
	}

	var claim *Claim

	if t := c.openers(); t != nil {
		var err error
		if claim, err = t.Claim(path, access, share); err != nil {
			return nil, err
		}
	}

	f, err := os.OpenFile(path, osFlags(mode), 0o644)
	if err != nil {
		claim.Release()

		if mode == ModeRead && errors.Is(err, fs.ErrNotExist) {
			if data, ok := c.fallback(path); ok {
				file.data = memBacking{bytes.NewReader(data)}

				return file, nil
			}
		}

		return nil, hostError("open", path, err, StatusDEV)
	}

	claim.Attach(f)
	file.f, file.data, file.claim = f, osBacking{f}, claim

	if mode == ModeAppend {
		file.pos, _ = f.Seek(0, io.SeekEnd)
	}

	return file, nil
}

// osFlags are the host's open flags for mode, writing in place.
func osFlags(mode Mode) int {
	switch mode {
	case ModeWrite:
		return os.O_RDWR | os.O_CREATE | os.O_TRUNC
	case ModeAppend:
		return os.O_RDWR | os.O_CREATE
	case ModeUpdate:
		return os.O_RDWR
	}

	return os.O_RDONLY
}

// openReplacing opens file, ModeWrite replacing at close, on a temporary
// file in the same directory with the old file's permissions (or 0644
// less the umask, as os.Create gives).
func (c *Context) openReplacing(file *File, access, share Ops) (*File, error) {
	perm := fs.FileMode(0o644)
	if info, err := os.Stat(file.path); err == nil {
		perm = info.Mode().Perm()
	}

	f, err := CreateTemp(file.path, perm)
	if err != nil {
		return nil, hostError("open", file.path, err, StatusDEV)
	}

	file.f, file.data, file.temp = f, osBacking{f}, f.Name()

	if t := c.openers(); t != nil {
		file.claim, _ = t.Claim(f.Name(), access, share) // a new file conflicts with nothing
	}

	return file, nil
}

// CreateTemp makes a temporary file to replace path with: in path's
// directory, so the rename that replaces it stays on one file system, and
// named with a dot first, so a listing passes over it. An error names
// path, not the temporary file.
func CreateTemp(path string, perm fs.FileMode) (*os.File, error) {
	for try := 0; ; try++ {
		name := filepath.Join(filepath.Dir(path), fmt.Sprintf(".%s.%d.%d", filepath.Base(path), os.Getpid(), try))

		f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, perm)
		if err == nil || !errors.Is(err, fs.ErrExist) || try >= 100 {
			var pe *fs.PathError
			if err != nil && errors.As(err, &pe) {
				err = &fs.PathError{Op: "create", Path: path, Err: pe.Err}
			}

			return f, err
		}
	}
}

// fallback is the bytes of one of govax's own files that the context's
// Fallback finds for path, a bare name.
func (c *Context) fallback(path string) ([]byte, bool) {
	if c == nil || c.Fallback == nil || path != filepath.Base(path) {
		return nil, false
	}

	data, err := c.Fallback(path)

	return data, err == nil
}

// Path is the host path the file was opened by.
func (f *File) Path() string { return f.path }

// Mode is the mode the file was opened in.
func (f *File) Mode() Mode { return f.mode }

// check is nil when f may do an operation that reads (read) or writes,
// and the failure when it may not: RMS$_IFI for a closed file, RMS$_FAC
// for an operation the mode doesn't allow.
func (f *File) check(op string, write bool) error {
	switch {
	case f == nil || f.closed:
		return fail(op, "", StatusIFI)
	case write && (f.mode == ModeRead || f.f == nil):
		return fail(op, f.path, StatusFAC)
	case !write && f.mode == ModeAppend:
		return fail(op, f.path, StatusFAC)
	}

	return nil
}

// GetRecord reads the next record from the position: a text line (its
// LF, and a CR before it, dropped; a last line with no LF is a line), or
// a counted record with Options.Counted. At the end it is RMS$_EOF. The
// whole record is returned; a caller with a smaller buffer says RMS$_RTB.
func (f *File) GetRecord() ([]byte, error) {
	if err := f.check("read", false); err != nil {
		return nil, err
	}

	if f.records == nil || f.recPos != f.pos {
		f.records = bufio.NewReader(io.NewSectionReader(f.data, f.pos, math.MaxInt64-f.pos))
		f.recPos = f.pos
	}

	var (
		rec []byte
		n   int64
		err error
	)

	if f.opts.Counted {
		rec, n, err = f.countedRecord()
	} else {
		rec, n, err = f.textLine()
	}

	f.pos += n
	f.recPos = f.pos

	if err != nil {
		f.records = nil

		return nil, hostError("read", f.path, err, StatusRER)
	}

	return rec, nil
}

// textLine reads a text line from the record reader, and how many bytes
// it took.
func (f *File) textLine() ([]byte, int64, error) {
	line, err := f.records.ReadBytes('\n')
	n := int64(len(line))

	if errors.Is(err, io.EOF) {
		if len(line) == 0 {
			return nil, 0, io.EOF
		}

		err = nil
	}

	if err != nil {
		return nil, n, err
	}

	line = bytes.TrimSuffix(line, []byte("\n"))
	if len(line) < int(n) {
		line = bytes.TrimSuffix(line, []byte("\r"))
	}

	return line, n, nil
}

// countedRecord reads a counted record from the record reader, and how
// many bytes it took: a little-endian length word, the record, and a pad
// byte after an odd length; a length of FFFF skips to the next block.
func (f *File) countedRecord() ([]byte, int64, error) {
	var taken int64

	for {
		var word [2]byte
		if _, err := io.ReadFull(f.records, word[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return nil, taken, io.EOF
			}

			return nil, taken, fmt.Errorf("a record's length: %w", err)
		}

		taken += 2

		length := int(binary.LittleEndian.Uint16(word[:]))
		if length == endOfBlock {
			skip := (BlockSize - (f.pos+taken)%BlockSize) % BlockSize
			n, err := f.records.Discard(int(skip))
			taken += int64(n)

			if err != nil {
				return nil, taken, io.EOF
			}

			continue
		}

		rec := make([]byte, length+length%2)
		n, err := io.ReadFull(f.records, rec)
		taken += int64(n)

		if err != nil {
			return nil, taken, fmt.Errorf("a %d-byte record: %w", length, io.ErrUnexpectedEOF)
		}

		return rec[:length], taken, nil
	}
}

// PutRecord writes a record at the position: a text line and the host's
// line end, or a counted record with Options.Counted (at most 65,534
// bytes: RMS$_RSZ for a longer one).
func (f *File) PutRecord(rec []byte) error {
	if err := f.check("write", true); err != nil {
		return err
	}

	var b []byte

	if f.opts.Counted {
		if len(rec) >= endOfBlock {
			return fail("write", f.path, StatusRSZ)
		}

		b = binary.LittleEndian.AppendUint16(nil, uint16(len(rec)))
		b = append(b, rec...)

		if len(rec)%2 != 0 {
			b = append(b, 0)
		}
	} else {
		b = append(append([]byte(nil), rec...), lineEnd...)
	}

	return f.write(b)
}

// Read reads up to n bytes from the position. None left is RMS$_EOF.
func (f *File) Read(n int) ([]byte, error) {
	if err := f.check("read", false); err != nil {
		return nil, err
	}

	buf := make([]byte, n)

	got, err := f.data.ReadAt(buf, f.pos)
	f.pos += int64(got)

	switch {
	case got > 0:
		return buf[:got], nil
	case err == nil || errors.Is(err, io.EOF):
		return nil, fail("read", f.path, StatusEOF)
	}

	return nil, hostError("read", f.path, err, StatusRER)
}

// ReadAll reads from the position to the end of the file, and leaves the
// position there; at the end it is empty, not RMS$_EOF (a whole-file
// reader's read of an empty file).
func (f *File) ReadAll() ([]byte, error) {
	if err := f.check("read", false); err != nil {
		return nil, err
	}

	size, err := f.data.Size()
	if err != nil {
		return nil, hostError("read", f.path, err, StatusRER)
	}

	buf := make([]byte, max(size-f.pos, 0))

	got, err := f.data.ReadAt(buf, f.pos)
	f.pos += int64(got)

	if err != nil && !errors.Is(err, io.EOF) {
		return nil, hostError("read", f.path, err, StatusRER)
	}

	return buf[:got], nil
}

// ReadAt reads len(p) bytes at the byte offset off, as io.ReaderAt does
// (fewer only at the end of the file, with io.EOF), and leaves the
// position where it was: a reader of blocks that keeps its own place,
// such as BACKUP's of a save set. A host failure is an *Error.
func (f *File) ReadAt(p []byte, off int64) (int, error) {
	if err := f.check("read", false); err != nil {
		return 0, err
	}

	n, err := f.data.ReadAt(p, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return n, hostError("read", f.path, err, StatusRER)
	}

	return n, err
}

// Write writes b at the position (after the end, for ModeAppend).
func (f *File) Write(b []byte) error {
	if err := f.check("write", true); err != nil {
		return err
	}

	return f.write(b)
}

// write writes b at the position, and moves past it. What the record
// reader had read ahead may be what b changes, so it is dropped.
func (f *File) write(b []byte) error {
	f.records = nil

	if f.mode == ModeAppend {
		if end, err := f.f.Seek(0, io.SeekEnd); err == nil {
			f.pos = end
		}
	}

	n, err := f.f.WriteAt(b, f.pos)
	f.pos += int64(n)

	if err != nil {
		return hostError("write", f.path, err, StatusWER)
	}

	return nil
}

// ReadBlocks reads up to n bytes from virtual block vbn (1 is the first),
// as RMS's $READ reads them; vbn 0 reads from the position. The count is
// the caller's (a multiple of BlockSize, as a rule); fewer come back only
// at the end, and none past it is RMS$_EOF.
func (f *File) ReadBlocks(vbn uint32, n int) ([]byte, error) {
	if err := f.check("read", false); err != nil {
		return nil, err
	}

	if vbn != 0 {
		f.pos = int64(vbn-1) * BlockSize
	}

	return f.Read(n)
}

// WriteBlocks writes b at virtual block vbn (vbn 0: at the position),
// extending the file as needed.
func (f *File) WriteBlocks(vbn uint32, b []byte) error {
	if err := f.check("write", true); err != nil {
		return err
	}

	if f.mode == ModeAppend && vbn != 0 {
		return fail("write", f.path, StatusIOP)
	}

	if vbn != 0 {
		f.pos = int64(vbn-1) * BlockSize
	}

	return f.write(b)
}

// Position is the byte offset the next read or write starts at.
func (f *File) Position() int64 { return f.pos }

// SetPosition sets the position; 0 rewinds. A negative position is
// RMS$_IOP; one past the end reads RMS$_EOF and writes there.
func (f *File) SetPosition(pos int64) error {
	if f == nil || f.closed {
		return fail("position", "", StatusIFI)
	}

	if pos < 0 {
		return fail("position", f.path, StatusIOP)
	}

	f.pos = pos

	return nil
}

// Size is the file's size in bytes now.
func (f *File) Size() (int64, error) {
	if f == nil || f.closed {
		return 0, fail("size", "", StatusIFI)
	}

	size, err := f.data.Size()
	if err != nil {
		return 0, hostError("size", f.path, err, StatusRER)
	}

	return size, nil
}

// Flush writes what the host holds for the file to its disk.
func (f *File) Flush() error {
	if err := f.check("flush", true); err != nil {
		return err
	}

	if err := f.f.Sync(); err != nil {
		return hostError("flush", f.path, err, StatusWER)
	}

	return nil
}

// Close closes the file, and gives up its place among the file's
// openers. A file ModeWrite replaces takes the old one's place now
// (Options.New: unless one has appeared meanwhile, RMS$_FEX, the new one
// discarded). Closing again is RMS$_IFI.
func (f *File) Close() error {
	if f == nil || f.closed {
		return fail("close", "", StatusIFI)
	}

	f.closed = true
	f.records = nil
	defer f.claim.Release()

	if f.f == nil {
		return nil
	}

	err := f.f.Close()

	if f.temp == "" {
		if err != nil {
			return hostError("close", f.path, err, StatusWER)
		}

		return nil
	}

	if err == nil && f.opts.New {
		if _, statErr := os.Lstat(f.path); statErr == nil {
			err = fail("close", f.path, StatusFEX)
		}
	}

	if err == nil {
		err = os.Rename(f.temp, f.path)
	}

	if err != nil {
		_ = os.Remove(f.temp)

		return hostError("close", f.path, err, StatusWER)
	}

	return nil
}

// Discard closes the file and deletes it: a file ModeWrite was replacing
// is dropped and the old one kept; any other is deleted, as Delete would,
// once this open has let it go.
func (f *File) Discard(c *Context) error {
	if f == nil || f.closed {
		return fail("close", "", StatusIFI)
	}

	if f.temp != "" {
		f.closed = true
		f.records = nil
		f.claim.Release()
		_ = f.f.Close()

		if err := os.Remove(f.temp); err != nil {
			return hostError("delete", f.path, err, StatusDEV)
		}

		return nil
	}

	if err := f.Close(); err != nil {
		return err
	}

	if f.f == nil {
		return nil // one of govax's own files, which isn't deleted
	}

	return c.Delete(f.path)
}
