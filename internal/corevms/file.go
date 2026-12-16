package corevms

import (
	"os"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/vm"
)

// exe_open's mode argument is the flags bitmask exe_open passes straight
// through to the host's own POSIX open(2), whose O_WRONLY/O_CREAT/O_TRUNC/
// O_APPEND bit values are platform-defined (the C source's own portability
// wrinkle, not one this port introduces) — mapped below using the common
// Linux/glibc bit values (arch.h's own eVAX build target, see
// reference/CLAUDE.md's build notes) since that's the one concrete platform
// this project's own reference build documents.
const (
	posixOWronly = 0x0001
	posixORdwr   = 0x0002
	posixOCreat  = 0x0040
	posixOTrunc  = 0x0200
	posixOAppend = 0x0400
)

// exeOpenMode is the host file layer's open (internal/hfs) for an
// EXE$OPEN with flags, POSIX open(2)'s as posixFlagsToGo reads them: a
// read-only open reads; O_APPEND writes after the end; O_TRUNC, or a file
// O_CREAT makes, writes the file afresh in place; any other open that
// writes updates the file in place. ok is false for a file that isn't
// there and that the flags don't make (open(2)'s ENOENT), as ctx sees it.
func exeOpenMode(ctx *hfs.Context, path string, flags int) (hfs.Mode, bool) {
	if flags&(os.O_WRONLY|os.O_RDWR) == 0 {
		return hfs.ModeRead, true
	}

	_, statErr := ctx.Stat(path)
	exists := statErr == nil

	switch {
	case !exists && flags&os.O_CREATE == 0:
		return 0, false
	case flags&os.O_APPEND != 0:
		return hfs.ModeAppend, true
	case flags&os.O_TRUNC != 0 || !exists:
		return hfs.ModeWrite, true
	}

	return hfs.ModeUpdate, true
}

func posixFlagsToGo(mode uint32) int {
	flags := os.O_RDONLY

	switch {
	case mode&posixORdwr != 0:
		flags = os.O_RDWR

	case mode&posixOWronly != 0:
		flags = os.O_WRONLY
	}

	if mode&posixOCreat != 0 {
		flags |= os.O_CREATE
	}

	if mode&posixOTrunc != 0 {
		flags |= os.O_TRUNC
	}

	if mode&posixOAppend != 0 {
		flags |= os.O_APPEND
	}

	return flags
}

// shimExeOpen is EXE$OPEN. The file is opened through the host file layer
// (internal/hfs), in the process's host context: the privilege gate
// (vax.sysprv.host, hostaccess.go) is asked first, and the open is one of
// the file's openers among other programs' and the commands', sharing by
// RMS's default (a reader shares reading, a writer nothing). A refused
// open fails before the file is touched. Every failure is -1, as a failed
// open(2) is.
func shimExeOpen(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) < 2 {
		return 0, nil
	}

	name, err := loadString(env, argv[0], 255)
	if err != nil {
		return 0, err
	}

	// A write is in place (Direct), as open(2)'s is: a program that
	// writes a file and reads it back sees what it wrote.
	ctx := env.HostContext()
	ctx.Fallback = nil

	mode, ok := exeOpenMode(ctx, name, posixFlagsToGo(argv[1]))
	if !ok {
		return 0xFFFFFFFF, nil
	}

	f, err := ctx.Open(name, mode, hfs.Options{Direct: true})
	if err != nil {
		return 0xFFFFFFFF, nil // -1, matching a failed open()
	}

	fid := env.nextFID
	env.nextFID++
	env.openFiles[fid] = f

	return fid, nil
}

// shimExeClose is EXE$CLOSE.
func shimExeClose(env *Environment, argv []uint32) (uint32, error) {
	fid := argv[0]
	env.closeHostFile(fid)

	return fid, nil
}

// closeHostFile closes the host file open as descriptor fid, if it is,
// which gives up its place among the file's openers.
func (env *Environment) closeHostFile(fid uint32) {
	if f, ok := env.openFiles[fid]; ok {
		_ = f.Close()
		delete(env.openFiles, fid)
	}
}

// shimExeRead is EXE$READ. fid 0 reads a line from the process's terminal,
// matching exe_read's own fgets(io_buff, len, stdin) special case. The
// read waits as DECC$GETS's and EXE$INPUT's do, in LEF with the shim run
// again (readSharedConsoleLine), so the other processes run meanwhile:
// reading the terminal in place would stop the whole machine until this
// process's user typed a line (docs/SECURITY.md, audit 1, finding S1-4).
func shimExeRead(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) != 3 {
		return 0, nil
	}

	fid, addr, length := argv[0], argv[1], argv[2]

	var data []byte

	if fid == 0 {
		line, err := readSharedConsoleLine(env, int(length))
		if err != nil {
			return 0, err // waiting for the line: called again
		}

		data = []byte(line)

		if n := len(data); n > 0 && data[n-1] == '\r' {
			data = data[:n-1]
		}
	} else {
		f, ok := env.openFiles[fid]
		if !ok {
			return 0, nil
		}

		return readHostPieces(env, f, addr, length), nil
	}

	for i, b := range data {
		if err := env.mem.StoreByte(env.cpu, addr+uint32(i), b); err != nil {
			return 0, nil
		}
	}

	return uint32(len(data)), nil
}

// exePiece is the most bytes EXE$READ and EXE$WRITE hold at once. Their
// lengths are longwords a program passes, and holding one whole would let
// a program ask for 4 GB (SECURITY.md, S2-5).
const exePiece = 64 * 1024

// readHostPieces is EXE$READ of a host file: up to length bytes into addr, a
// piece at a time, until a piece comes back short. A buffer the caller
// can't write is no read (0), as a store that fails is; the buffer is
// checked before anything is read, so a length past it costs nothing.
func readHostPieces(env *Environment, f *hfs.File, addr, length uint32) uint32 {
	if !env.accessible(addr, length, vm.AccessWrite) {
		return 0
	}

	var got uint32

	for got < length {
		data, err := f.Read(int(min(length-got, exePiece)))
		if err != nil { // nothing at the end, or on an error
			break
		}

		for i, b := range data {
			if err := env.mem.StoreByte(env.cpu, addr+got+uint32(i), b); err != nil {
				return 0
			}
		}

		got += uint32(len(data))

		if len(data) < exePiece {
			break
		}
	}

	return got
}

// shimExeWrite is EXE$WRITE. fid 1 is special-cased straight to the console,
// matching exe_write's own "cheat for formatting purposes" comment.
func shimExeWrite(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) != 3 {
		return 0, nil
	}

	fid, addr, length := argv[0], argv[1], argv[2]

	// The buffer is checked whole before a byte is written, as the copy
	// of it once was, then written a piece at a time (exePiece).
	if !env.accessible(addr, length, vm.AccessRead) {
		return 0, nil
	}

	var write func([]byte) error

	switch f, ok := env.openFiles[fid]; {
	case fid == 1:
		if err := env.awaitTerminalOutput(); err != nil {
			return 0, err
		}

		out := env.consoleOut()
		if out == nil {
			return length, nil
		}

		write = func(b []byte) error {
			_, err := out.Write(b)

			return err
		}

	case !ok:
		return 0, nil

	default:
		write = f.Write
	}

	buf := make([]byte, min(length, exePiece))

	for done := uint32(0); done < length; {
		n := min(length-done, exePiece)

		for i := range n {
			b, err := env.mem.LoadByte(env.cpu, addr+done+i)
			if err != nil {
				return 0, nil
			}

			buf[i] = b
		}

		if err := write(buf[:n]); err != nil {
			return 0, nil
		}

		done += n
	}

	return length, nil
}

func registerFileShims(t *ShimTable) {
	t.Register(4, "EXE$OPEN", shimExeOpen)
	t.Register(5, "EXE$CLOSE", shimExeClose)
	t.Register(6, "EXE$READ", shimExeRead)
	t.Register(7, "EXE$WRITE", shimExeWrite)
}
