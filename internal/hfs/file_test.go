package hfs

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/obj"
)

// write makes the host file name in dir holding text, and returns its
// path.
func write(t *testing.T, dir, name, text string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	return path
}

// contents is the host file at path's text.
func contents(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// open opens path in mode with opts through c, failing the test if it
// can't.
func open(t *testing.T, c *Context, path string, mode Mode, opts Options) *File {
	t.Helper()

	f, err := c.Open(path, mode, opts)
	if err != nil {
		t.Fatalf("Open(%s, %d): %v", path, mode, err)
	}

	return f
}

// wantStatus fails the test unless err's condition is want.
func wantStatus(t *testing.T, what string, err error, want uint32) {
	t.Helper()

	if got := Status(err); got != want {
		t.Errorf("%s: status %08X (%v), want %08X", what, got, err, want)
	}
}

// records reads every record of f to its end.
func records(t *testing.T, f *File) []string {
	t.Helper()

	var out []string

	for {
		rec, err := f.GetRecord()
		if err != nil {
			wantStatus(t, "the last GetRecord", err, StatusEOF)

			return out
		}

		out = append(out, string(rec))
	}
}

func TestTextRecords(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "a.txt", "one\r\ntwo\n\nlast has no LF\rstill")
	c := &Context{}

	f := open(t, c, path, ModeRead, Options{})
	defer f.Close()

	got := records(t, f)
	want := []string{"one", "two", "", "last has no LF\rstill"}

	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("records %q, want %q", got, want)
	}
}

func TestReplaceOnClose(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "r.txt", "old\n")

	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}

	c := &Context{Openers: &Openers{}}

	// A reader of the old file isn't in a replacing writer's way.
	reader := open(t, c, path, ModeRead, Options{})
	defer reader.Close()

	w := open(t, c, path, ModeWrite, Options{})

	for _, line := range []string{"new 1", "new 2"} {
		if err := w.PutRecord([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}

	if got := contents(t, path); got != "old\n" {
		t.Errorf("before the close, the file holds %q", got)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	want := "new 1" + string(lineEnd) + "new 2" + string(lineEnd)
	if got := contents(t, path); got != want {
		t.Errorf("after the close, %q, want %q", got, want)
	}

	if info, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("the new file's permissions: %v, %v; want the old file's 0600", info.Mode(), err)
	}

	// The reader still has the old one.
	if got := records(t, reader); len(got) != 1 || got[0] != "old" {
		t.Errorf("the reader reads %q, want the old file", got)
	}

	// No temporary file is left.
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("the directory holds %d entries, want 1", len(entries))
	}
}

func TestNewAndDiscard(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "n.txt", "kept\n")
	c := &Context{}

	_, err := c.Open(path, ModeWrite, Options{New: true})
	wantStatus(t, "New over a file that exists", err, StatusFEX)

	// A replacing write discarded leaves the old file.
	w := open(t, c, path, ModeWrite, Options{})
	_ = w.PutRecord([]byte("dropped"))

	if err := w.Discard(c); err != nil {
		t.Fatal(err)
	}

	if got := contents(t, path); got != "kept\n" {
		t.Errorf("after a discarded write, %q", got)
	}

	// New, and a file of the name appears before the close.
	fresh := filepath.Join(dir, "fresh.txt")
	w = open(t, c, fresh, ModeWrite, Options{New: true})
	write(t, dir, "fresh.txt", "first\n")
	wantStatus(t, "New's close over a file made meanwhile", w.Close(), StatusFEX)

	if got := contents(t, fresh); got != "first\n" {
		t.Errorf("the file made meanwhile holds %q", got)
	}

	// Discard of a file read deletes it.
	r := open(t, c, path, ModeRead, Options{})
	if err := r.Discard(c); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("after Discard of a file read: %v, want it gone", err)
	}
}

func TestDirectAppendUpdate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "d.txt", "a long first line\n")
	c := &Context{}

	// Direct empties the file at the open.
	w := open(t, c, path, ModeWrite, Options{Direct: true})
	if got := contents(t, path); got != "" {
		t.Errorf("after a direct open, %q, want it empty", got)
	}

	_ = w.Write([]byte("abc"))
	_ = w.Close()

	// Append writes after the end, and makes a file that isn't there.
	a := open(t, c, path, ModeAppend, Options{})
	_ = a.Write([]byte("def"))

	if _, err := a.Read(1); Status(err) != StatusFAC {
		t.Errorf("a read in ModeAppend: %v, want RMS$_FAC", err)
	}

	_ = a.Close()

	if got := contents(t, path); got != "abcdef" {
		t.Errorf("after the append, %q", got)
	}

	made := filepath.Join(dir, "made.txt")
	a = open(t, c, made, ModeAppend, Options{})
	_ = a.PutRecord([]byte("x"))
	_ = a.Close()

	if got := contents(t, made); got != "x"+string(lineEnd) {
		t.Errorf("an append to a new file made %q", got)
	}

	// Update reads and writes in place.
	u := open(t, c, path, ModeUpdate, Options{})
	if b, err := u.Read(2); err != nil || string(b) != "ab" {
		t.Fatalf("update's read: %q, %v", b, err)
	}

	_ = u.Write([]byte("XY"))
	_ = u.SetPosition(0)

	if b, _ := u.Read(10); string(b) != "abXYef" {
		t.Errorf("after the update, %q", b)
	}

	_ = u.Close()

	_, err := c.Open(filepath.Join(dir, "none.txt"), ModeUpdate, Options{})
	wantStatus(t, "an update of a file that isn't there", err, StatusFNF)
}

func TestCountedRecords(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	recs := [][]byte{[]byte("odd"), []byte("even"), {}, bytes.Repeat([]byte{7}, 600)}

	var buf bytes.Buffer
	if err := obj.WriteRecords(&buf, recs); err != nil {
		t.Fatal(err)
	}

	path := write(t, dir, "x.obj", buf.String())
	c := &Context{}

	// Read: as internal/obj wrote them.
	f := open(t, c, path, ModeRead, Options{Counted: true})

	for i, want := range recs {
		got, err := f.GetRecord()
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("record %d: %d bytes, %v; want %d bytes", i, len(got), err, len(want))
		}
	}

	_, err := f.GetRecord()
	wantStatus(t, "after the last record", err, StatusEOF)
	_ = f.Close()

	// Written: as internal/obj reads them.
	out := filepath.Join(dir, "y.obj")
	w := open(t, c, out, ModeWrite, Options{Counted: true})

	for _, r := range recs {
		if err := w.PutRecord(r); err != nil {
			t.Fatal(err)
		}
	}

	wantStatus(t, "a record too long", w.PutRecord(make([]byte, endOfBlock)), StatusRSZ)
	_ = w.Close()

	back, err := obj.ReadRecords(strings.NewReader(contents(t, out)))
	if err != nil || len(back) != len(recs) {
		t.Fatalf("obj.ReadRecords: %d records, %v", len(back), err)
	}

	// A length of FFFF skips the rest of its block.
	block := make([]byte, BlockSize)
	copy(block, []byte{2, 0, 'h', 'i', 0xFF, 0xFF})
	block = append(block, 1, 0, 'z', 0)
	path = write(t, dir, "z.obj", string(block))
	f = open(t, c, path, ModeRead, Options{Counted: true})

	if got := records(t, f); strings.Join(got, ",") != "hi,z" {
		t.Errorf("across an end of block: %q", got)
	}
}

func TestBytesAndBlocks(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	data := make([]byte, 2*BlockSize+100)

	for i := range data {
		data[i] = byte(i / BlockSize)
	}

	path := write(t, dir, "b.sav", string(data))
	c := &Context{}
	f := open(t, c, path, ModeRead, Options{})

	b, err := f.ReadBlocks(2, BlockSize)
	if err != nil || len(b) != BlockSize || b[0] != 1 {
		t.Errorf("block 2: %d bytes, first %v, %v", len(b), b[:1], err)
	}

	// Block 0 reads on from the position: the short last block.
	if b, err = f.ReadBlocks(0, BlockSize); err != nil || len(b) != 100 || b[0] != 2 {
		t.Errorf("the next block: %d bytes, %v", len(b), err)
	}

	_, err = f.ReadBlocks(0, BlockSize)
	wantStatus(t, "past the end", err, StatusEOF)

	_, err = f.ReadBlocks(9, BlockSize)
	wantStatus(t, "block 9", err, StatusEOF)

	if size, _ := f.Size(); size != int64(len(data)) {
		t.Errorf("Size %d", size)
	}

	_ = f.Close()

	// Blocks written extend the file.
	w := open(t, c, filepath.Join(dir, "w.sav"), ModeWrite, Options{Direct: true})
	if err := w.WriteBlocks(3, bytes.Repeat([]byte{9}, BlockSize)); err != nil {
		t.Fatal(err)
	}

	if size, _ := w.Size(); size != 3*BlockSize {
		t.Errorf("after writing block 3, %d bytes", size)
	}

	_ = w.Close()
}

func TestMixedModes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "m.txt", "first\nsecond\nthird\n")
	c := &Context{}
	f := open(t, c, path, ModeUpdate, Options{})

	if rec, _ := f.GetRecord(); string(rec) != "first" {
		t.Errorf("record 1: %q", rec)
	}

	if f.Position() != 6 {
		t.Errorf("after a record, the position is %d, want 6", f.Position())
	}

	if b, _ := f.Read(3); string(b) != "sec" {
		t.Errorf("bytes after a record: %q", b)
	}

	if rec, _ := f.GetRecord(); string(rec) != "ond" {
		t.Errorf("a record after bytes: %q", rec)
	}

	// A write where the record reader had read ahead is seen.
	_ = f.Write([]byte("THIRD"))
	_ = f.SetPosition(13)

	if rec, _ := f.GetRecord(); string(rec) != "THIRD" {
		t.Errorf("after the write: %q", rec)
	}

	wantStatus(t, "a negative position", f.SetPosition(-1), StatusIOP)
	_ = f.Close()
}

func TestFileStatuses(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := write(t, dir, "s.txt", "x\n")
	c := &Context{}

	_, err := c.Open(filepath.Join(dir, "missing.txt"), ModeRead, Options{})
	wantStatus(t, "a missing file", err, StatusFNF)

	_, err = c.Open(filepath.Join(dir, "nodir", "a.txt"), ModeRead, Options{})
	wantStatus(t, "a missing directory", err, StatusDNF)

	_, err = c.Open(filepath.Join(dir, "nodir", "a.txt"), ModeWrite, Options{Direct: true})
	wantStatus(t, "a write in a missing directory", err, StatusDNF)

	_, err = c.Open(dir, ModeRead, Options{})
	wantStatus(t, "a directory", err, StatusIsDir)

	_, err = c.Open(filepath.Join(path, "under-a-file"), ModeRead, Options{})
	wantStatus(t, "a path through a file", err, StatusDNF)

	f := open(t, c, path, ModeRead, Options{})
	wantStatus(t, "a write in ModeRead", f.Write([]byte("y")), StatusFAC)
	_ = f.Close()

	_, err = f.GetRecord()
	wantStatus(t, "a read after the close", err, StatusIFI)
	wantStatus(t, "a second close", f.Close(), StatusIFI)

	// Every operation asks the privilege gate.
	denied := &Context{MayUse: func() bool { return false }}
	_, err = denied.Open(path, ModeRead, Options{})
	wantStatus(t, "an open without the privilege", err, StatusPRV)
}

func TestFallback(t *testing.T) {
	t.Parallel()

	const name = "hfs-fallback-test-file.mlb"

	c := &Context{Fallback: func(n string) ([]byte, error) {
		if n == name {
			return []byte("one\ntwo\n"), nil
		}

		return nil, os.ErrNotExist
	}}

	f := open(t, c, name, ModeRead, Options{})
	if got := records(t, f); strings.Join(got, ",") != "one,two" {
		t.Errorf("the fallback file's records: %q", got)
	}

	wantStatus(t, "a write to a fallback file", f.Write([]byte("x")), StatusFAC)

	if err := f.Discard(c); err != nil {
		t.Errorf("Discard of a fallback file: %v", err)
	}

	// Only a bare name, and only to read.
	_, err := c.Open(filepath.Join(t.TempDir(), name), ModeRead, Options{})
	wantStatus(t, "a path with a directory", err, StatusFNF)

	_, err = c.Open(name, ModeUpdate, Options{})
	wantStatus(t, "an update", err, StatusFNF)
}

// TestReadAll reads from the position to the end, and leaves the position
// there: the whole file, the rest after a record, and nothing (not
// RMS$_EOF) at the end or of an empty file. An append can't read.
func TestReadAll(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "all.txt", "one\ntwo\n")
	c := &Context{}

	f := open(t, c, path, ModeRead, Options{})
	defer func() { _ = f.Close() }()

	if got, err := f.ReadAll(); err != nil || string(got) != "one\ntwo\n" {
		t.Errorf("ReadAll = %q, %v", got, err)
	}

	if got, err := f.ReadAll(); err != nil || len(got) != 0 {
		t.Errorf("ReadAll at the end = %q, %v; want nothing", got, err)
	}

	if err := f.SetPosition(0); err != nil {
		t.Fatal(err)
	}

	if _, err := f.GetRecord(); err != nil {
		t.Fatal(err)
	}

	if got, err := f.ReadAll(); err != nil || string(got) != "two\n" || f.Position() != 8 {
		t.Errorf("ReadAll after a record = %q at %d, %v", got, f.Position(), err)
	}

	empty := open(t, c, write(t, dir, "empty.txt", ""), ModeRead, Options{})
	defer func() { _ = empty.Close() }()

	if got, err := empty.ReadAll(); err != nil || len(got) != 0 {
		t.Errorf("ReadAll of an empty file = %q, %v", got, err)
	}

	appender := open(t, c, path, ModeAppend, Options{})
	defer func() { _ = appender.Close() }()

	_, err := appender.ReadAll()
	wantStatus(t, "ReadAll of an append", err, StatusFAC)
}

// TestReadAt reads at an offset and leaves the position where it was:
// fewer bytes only at the end, with io.EOF. An append can't read.
func TestReadAt(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "at.txt", "abcdefgh")
	c := &Context{}

	f := open(t, c, path, ModeRead, Options{})
	defer func() { _ = f.Close() }()

	buf := make([]byte, 3)
	if n, err := f.ReadAt(buf, 2); err != nil || n != 3 || string(buf) != "cde" || f.Position() != 0 {
		t.Errorf("ReadAt(2) = %d %q, %v, position %d", n, buf[:n], err, f.Position())
	}

	if n, err := f.ReadAt(buf, 6); !errors.Is(err, io.EOF) || n != 2 || string(buf[:n]) != "gh" {
		t.Errorf("ReadAt(6) = %d %q, %v; want 2 bytes and io.EOF", n, buf[:n], err)
	}

	appender := open(t, c, path, ModeAppend, Options{})
	defer func() { _ = appender.Close() }()

	_, err := appender.ReadAt(buf, 0)
	wantStatus(t, "ReadAt of an append", err, StatusFAC)
}
