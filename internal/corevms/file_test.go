package corevms

import (
	"errors"
	"os"
	"runtime"
	"testing"

	"github.com/tucats/govax/internal/rms"
)

const testGreeting = "hello"

func TestShimExeOpenWriteReadClose(t *testing.T) {
	env, _ := fixture()
	dir := t.TempDir()
	fn := dir + "/exe_file.txt"

	nameAddr := uint32(0x1000)
	putString(t, env, nameAddr, fn)

	fid, err := shimExeOpen(env, []uint32{nameAddr, posixOWronly | posixOCreat | posixOTrunc})
	if err != nil {
		t.Fatal(err)
	}

	if fid == 0xFFFFFFFF {
		t.Fatal("exe_open failed")
	}

	dataAddr := uint32(0x2000)
	putString(t, env, dataAddr, testGreeting)

	n, err := shimExeWrite(env, []uint32{fid, dataAddr, 5})
	if err != nil {
		t.Fatal(err)
	}

	if n != 5 {
		t.Errorf("wrote %d bytes, want 5", n)
	}

	if _, err := shimExeClose(env, []uint32{fid}); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(fn)
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != testGreeting {
		t.Errorf("file contents = %q, want \"hello\"", got)
	}

	// Re-open for reading.
	fid2, err := shimExeOpen(env, []uint32{nameAddr, 0 /* O_RDONLY */})
	if err != nil {
		t.Fatal(err)
	}

	readAddr := uint32(0x3000)

	n, err = shimExeRead(env, []uint32{fid2, readAddr, 10})
	if err != nil {
		t.Fatal(err)
	}

	if n != 5 {
		t.Errorf("read %d bytes, want 5", n)
	}

	readBack, err := loadString(env, readAddr, 10)
	if err != nil {
		t.Fatal(err)
	}

	if readBack != testGreeting {
		t.Errorf("read back = %q, want \"hello\"", readBack)
	}
}

func TestShimExeOpenFailure(t *testing.T) {
	env, _ := fixture()
	nameAddr := uint32(0x1000)
	putString(t, env, nameAddr, "/nonexistent/dir/file.txt")

	fid, err := shimExeOpen(env, []uint32{nameAddr, 0})
	if err != nil {
		t.Fatal(err)
	}

	if fid != 0xFFFFFFFF {
		t.Errorf("fid = %#x, want -1 (open should fail)", fid)
	}
}

func TestShimExeWriteToConsole(t *testing.T) {
	env, out := fixture()
	dataAddr := uint32(0x1000)
	putString(t, env, dataAddr, "console text")

	n, err := shimExeWrite(env, []uint32{1, dataAddr, 12})
	if err != nil {
		t.Fatal(err)
	}

	if n != 12 {
		t.Errorf("n = %d, want 12", n)
	}

	if out.String() != "console text" {
		t.Errorf("console output = %q, want \"console text\"", out.String())
	}
}

// TestShimExeOpenSharing: host files opened by EXE$OPEN are shared by
// RMS's rule (docs/planning/PHASE-49 - record updates and locks.md, subtask
// 11): two processes may read a file together, but a writer and a reader may
// not have it open at once either way round; a refused truncating open leaves
// the file alone; a close, or the process's rundown, lets the next open in.
func TestShimExeOpenSharing(t *testing.T) {
	env, _ := fixture()
	other := newProcess(t, env)

	fn := t.TempDir() + "/shared.txt"
	if err := os.WriteFile(fn, []byte(testGreeting), 0o644); err != nil {
		t.Fatal(err)
	}

	const nameAddr = uint32(0x1000)

	putString(t, env, nameAddr, fn)

	open := func(p *Environment, flags uint32) uint32 {
		t.Helper()

		fid, err := shimExeOpen(p, []uint32{nameAddr, flags})
		if err != nil {
			t.Fatal(err)
		}

		return fid
	}

	const failed = 0xFFFFFFFF

	// Two readers share.
	r1 := open(env, 0)
	r2 := open(other, 0)

	if r1 == failed || r2 == failed {
		t.Fatalf("two readers: %#x, %#x; want both open", r1, r2)
	}

	// A writer can't join them, and its truncation doesn't happen.
	if fid := open(other, posixOWronly|posixOTrunc); fid != failed {
		t.Errorf("a writer joined two readers: %#x", fid)
	}

	if got, _ := os.ReadFile(fn); string(got) != testGreeting {
		t.Errorf("after the refused open, the file holds %q", got)
	}

	// With the readers gone, the writer gets it, and then a reader can't.
	_, _ = shimExeClose(env, []uint32{r1})
	_, _ = shimExeClose(other, []uint32{r2})

	w := open(other, posixOWronly|posixOAppend)
	if w == failed {
		t.Fatal("the writer was refused with no other opener")
	}

	if fid := open(env, 0); fid != failed {
		t.Errorf("a reader joined a writer: %#x", fid)
	}

	// The writer's image rundown (which closes its files) releases it.
	other.ImageRundown()

	if fid := open(env, 0); fid == failed || env.HostOpeners().Count() != 1 {
		t.Errorf("after the writer's rundown: %#x, %d files; want the reader open", fid, env.HostOpeners().Count())
	}
}

// TestShimExeOpenAndCommands: a program's EXE$OPEN of a host file and the
// commands' reads of it are openers in one table, the mount table's
// (docs/planning/PHASE-156 - host file system library.md, subtask 7): while
// the program has the file open to write, sharing nothing, TYPE's read
// (sharing everything) and COPY's (sharing reading) are RMS$_FLK; once it
// closes, both read. A program's read lets both in.
func TestShimExeOpenAndCommands(t *testing.T) {
	env, _ := fixture()
	env.System.Mounts = rms.NewMountTable()
	session := rms.NewSession(env.System.Mounts)

	fn := t.TempDir() + "/program.txt"
	if err := os.WriteFile(fn, []byte(testGreeting+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	const nameAddr = uint32(0x1000)

	putString(t, env, nameAddr, fn)

	loc := rms.FileLocation{Host: true, Name: fn}

	reads := func() (typeErr, copyErr error) {
		_, _, typeErr = session.ReadRecordFileWith(loc, rms.TextRecords, rms.ShareAll)
		_, _, copyErr = session.ReadRecordFile(loc, rms.TextRecords)

		return typeErr, copyErr
	}

	locked := func(err error) bool {
		var l *rms.LockedError

		return errors.As(err, &l) && l.Name == fn
	}

	w, err := shimExeOpen(env, []uint32{nameAddr, posixOWronly | posixOAppend})
	if err != nil || w == 0xFFFFFFFF {
		t.Fatalf("EXE$OPEN to write: %#x, %v", w, err)
	}

	if typeErr, copyErr := reads(); !locked(typeErr) || !locked(copyErr) {
		t.Errorf("reads of a file a program writes: TYPE %v, COPY %v; want RMS$_FLK", typeErr, copyErr)
	}

	_, _ = shimExeClose(env, []uint32{w})

	if typeErr, copyErr := reads(); typeErr != nil || copyErr != nil {
		t.Errorf("reads once the program closed: TYPE %v, COPY %v", typeErr, copyErr)
	}

	r, _ := shimExeOpen(env, []uint32{nameAddr, 0})
	defer func() { _, _ = shimExeClose(env, []uint32{r}) }()

	if typeErr, copyErr := reads(); typeErr != nil || copyErr != nil {
		t.Errorf("reads of a file a program reads: TYPE %v, COPY %v", typeErr, copyErr)
	}
}

// TestShimExeLengths holds EXE$READ and EXE$WRITE to SECURITY.md's S2-5:
// a length past the memory the caller can reach is no transfer (0), found
// before anything is allocated for it, and a transfer longer than a piece
// goes through whole, piece after piece.
func TestShimExeLengths(t *testing.T) {
	env, out := fixture()
	fn := t.TempDir() + "/exe_big.dat"

	nameAddr := uint32(0x1000)
	putString(t, env, nameAddr, fn)

	fid, err := shimExeOpen(env, []uint32{nameAddr, posixOWronly | posixOCreat | posixOTrunc})
	if err != nil || fid == 0xFFFFFFFF {
		t.Fatalf("exe_open: %v", err)
	}

	// 200 KB, three pieces and some, of a pattern no piece repeats.
	const big = 200 * 1024

	dataAddr := uint32(0x10000)
	for i := range uint32(big) {
		if err := env.mem.StoreByte(env.cpu, dataAddr+i, byte(i%251)); err != nil {
			t.Fatal(err)
		}
	}

	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)

	for _, f := range []uint32{fid, 1} {
		if n, err := shimExeWrite(env, []uint32{f, dataAddr, 0xFFFFFF00}); err != nil || n != 0 {
			t.Errorf("a 4 GB write to %d: %d, %v", f, n, err)
		}
	}

	runtime.ReadMemStats(&after)

	if n := after.TotalAlloc - before.TotalAlloc; n > 16<<20 {
		t.Errorf("the writes allocated %d MB", n>>20)
	}

	if out.Len() != 0 {
		t.Errorf("the console got %d bytes", out.Len())
	}

	if n, err := shimExeWrite(env, []uint32{fid, dataAddr, big}); err != nil || n != big {
		t.Fatalf("a 200 KB write: %d, %v", n, err)
	}

	if _, err := shimExeClose(env, []uint32{fid}); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(fn)
	if err != nil || len(got) != big {
		t.Fatalf("the file: %d bytes, %v", len(got), err)
	}

	for i, b := range got {
		if b != byte(i%251) {
			t.Fatalf("byte %d is %d", i, b)
		}
	}

	fid, err = shimExeOpen(env, []uint32{nameAddr, 0})
	if err != nil || fid == 0xFFFFFFFF {
		t.Fatalf("exe_open to read: %v", err)
	}

	if n, err := shimExeRead(env, []uint32{fid, 0x60000, 0xFFFFFF00}); err != nil || n != 0 {
		t.Errorf("a 4 GB read: %d, %v", n, err)
	}

	if n, err := shimExeRead(env, []uint32{fid, 0x60000, big + 100}); err != nil || n != big {
		t.Fatalf("a 200 KB read: %d, %v", n, err)
	}

	for i := range uint32(big) {
		b, _ := env.mem.LoadByte(env.cpu, 0x60000+i)
		if b != byte(i%251) {
			t.Fatalf("byte %d read back as %d", i, b)
		}
	}
}
