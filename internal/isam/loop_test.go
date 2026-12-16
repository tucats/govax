package isam

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

// The tests in this file hold the package to SECURITY.md's S2-1: a chain of
// buckets whose next pointers make a loop is the file's damage, reported as
// a CorruptError, never followed forever. Each takes a VMS file from
// testdata/idx88 and makes a loop in one of its levels.

// lastAlong walks a level of a file held in memory from its first bucket to
// the one marked last, reading the headers directly, and returns that
// bucket's VBN.
func lastAlong(t *testing.T, blocks memoryBlocks, first uint32) uint32 {
	t.Helper()

	vbn := first

	for range 10000 {
		at := int(vbn-1) * BlockSize
		if blocks[at+bktControl]&bktLast != 0 {
			return vbn
		}

		vbn = binary.LittleEndian.Uint32(blocks[at+bktNext:])
	}

	t.Fatalf("no last bucket along the level from VBN %d", first)

	return 0
}

// looped returns a copy of a file whose bucket at vbn is no longer marked
// last and names next as the one after it.
func looped(blocks memoryBlocks, vbn, next uint32) memoryBlocks {
	out := bytes.Clone(blocks)
	at := int(vbn-1) * BlockSize
	out[at+bktControl] &^= bktLast
	binary.LittleEndian.PutUint32(out[at+bktNext:], next)

	return out
}

// isLoop checks that err is a CorruptError naming a loop.
func isLoop(t *testing.T, what string, err error) {
	t.Helper()

	var corrupt *CorruptError

	switch {
	case err == nil:
		t.Errorf("%s: no error", what)
	case !errors.As(err, &corrupt):
		t.Errorf("%s: %v isn't a CorruptError", what, err)
	case !strings.Contains(corrupt.Where, "loops"):
		t.Errorf("%s: %v doesn't name a loop", what, err)
	}
}

// TestDataLevelLoop links a file's last data bucket back to its first: a walk,
// a search for a value above every key, the compression check, and Dump each
// stop at the loop.
func TestDataLevelLoop(t *testing.T) {
	t.Parallel()

	tried := 0

	for _, v := range probeFiles(t) {
		if _, skip := unreadable[v.name]; skip {
			continue
		}

		f, err := Open(v.blocks, v.attr)
		if err != nil || !f.Keys[0].HasIndex() || f.Keys[0].Type != String {
			continue
		}

		k := f.Keys[0]

		last := lastAlong(t, v.blocks, k.FirstData)
		if last == k.FirstData {
			continue // a single data bucket: looping it to itself is the case below
		}

		tried++

		g, err := Open(looped(v.blocks, last, k.FirstData), v.attr)
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}

		isLoop(t, v.name+" Walk", g.Walk(0, func(Entry) bool { return true }))

		_, err = g.CheckCompression()
		isLoop(t, v.name+" CheckCompression", err)

		isLoop(t, v.name+" Dump", g.Dump(&bytes.Buffer{}))

		// A value above every key goes along the data level past its end.
		_, err = g.Find(0, bytes.Repeat([]byte{0xFF}, k.Size), Next)
		isLoop(t, v.name+" Find", err)
	}

	if tried == 0 {
		t.Fatal("no file of the probe has two data buckets")
	}
}

// TestSelfLoop links a file's only (or last) data bucket to itself.
func TestSelfLoop(t *testing.T) {
	t.Parallel()

	f := openProbe(t, "S35")
	k := f.Keys[0]

	var source *vmsFile

	for _, v := range probeFiles(t) {
		if v.name == "S35" {
			source = v
		}
	}

	last := lastAlong(t, source.blocks, k.FirstData)

	g, err := Open(looped(source.blocks, last, last), source.attr)
	if err != nil {
		t.Fatal(err)
	}

	isLoop(t, "Walk", g.Walk(0, func(Entry) bool { return true }))
}

// TestIndexLevelLoop links a root index bucket to itself, as the survey's probe
// did: a search for a value above every key goes along the root's level, and
// before S2-1 never came back. Whether a value goes along the level depends on
// the key: for an ascending string key the root's last entry, written as FF
// bytes, still covers a value of FF bytes, but for S22's it doesn't. Some file
// must reach the loop, and none may give any other error.
func TestIndexLevelLoop(t *testing.T) {
	t.Parallel()

	tried, loops := 0, 0

	for _, v := range probeFiles(t) {
		if _, skip := unreadable[v.name]; skip {
			continue
		}

		f, err := Open(v.blocks, v.attr)
		if err != nil || f.Keys[0].RootLevel == 0 {
			continue
		}

		k := f.Keys[0]
		tried++

		g, err := Open(looped(v.blocks, k.RootVBN, k.RootVBN), v.attr)
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}

		_, err = g.Find(0, bytes.Repeat([]byte{0xFF}, k.Size), EqualOrNext)

		var corrupt *CorruptError

		switch {
		case err == nil, errors.Is(err, ErrNotFound):
		case errors.As(err, &corrupt) && strings.Contains(corrupt.Where, "loops"):
			loops++
		default:
			t.Errorf("%s: %v", v.name, err)
		}
	}

	if tried == 0 || loops == 0 {
		t.Fatalf("%d files with an index, %d reached the loop", tried, loops)
	}
}
