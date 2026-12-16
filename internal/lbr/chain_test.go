package lbr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// The tests in this file hold the package to SECURITY.md's S2-2: a library's
// chains of blocks (a module's records, the update history, an index's
// levels) that loop are a damaged library's, reported as an error, never
// followed until the host's memory runs out; and a forged next VBN doesn't
// grow the file to it.

// loopedModule makes a library with one module of records spanning several
// blocks, then zeroes the module's second block and links it to itself: the
// records read on into it are empty ones, block after block, and no
// end-of-module record ever comes. It returns the library and the module.
func loopedModule(t *testing.T) (*Updater, RFA) {
	t.Helper()

	u, err := NewUpdater(UpdateOptions{Type: TypeText, KeyLength: 31, Indexes: 1, Entries: 96})
	if err != nil {
		t.Fatal(err)
	}

	var rfa RFA

	for range 10 {
		if rfa, err = u.PutRecord(bytes.Repeat([]byte("X"), 200)); err != nil {
			t.Fatal(err)
		}
	}

	u.PutEnd()

	loop := rfa.VBN + 1
	b := u.block(loop)
	clear(b)
	binary.LittleEndian.PutUint32(b[dataLink:], loop)

	return u, rfa
}

// TestModuleChainLoop reads a module whose chain loops.
func TestModuleChainLoop(t *testing.T) {
	t.Parallel()

	u, rfa := loopedModule(t)

	if err := u.InsertKey(0, []byte("LOOP"), rfa); err != nil {
		t.Fatal(err)
	}

	lib, err := u.Library()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := lib.Module(rfa); !errors.Is(err, ErrChainLoop) {
		t.Errorf("Module: %v", err)
	}
}

// TestDeleteDataChainLoop deletes a module whose chain loops.
func TestDeleteDataChainLoop(t *testing.T) {
	t.Parallel()

	u, rfa := loopedModule(t)

	if err := u.DeleteData(rfa); !errors.Is(err, ErrChainLoop) {
		t.Errorf("DeleteData: %v", err)
	}
}

// TestHistoryChainLoop makes a history block holding one record that fills
// it to its end, links the block to itself, and claims the most records the
// header can count: a reader following it would give 65,535 copies.
func TestHistoryChainLoop(t *testing.T) {
	t.Parallel()

	u, err := NewUpdater(UpdateOptions{Type: TypeText, KeyLength: 31, Indexes: 1, Entries: 96, History: 20})
	if err != nil {
		t.Fatal(err)
	}

	if err := u.PutHistory([]byte("first")); err != nil {
		t.Fatal(err)
	}

	head := historyRFA(u.data, lhdHisHead)

	b := u.block(head.VBN)
	clear(b)
	binary.LittleEndian.PutUint32(b[dataLink:], head.VBN)

	size := blockSize - dataData - 4
	binary.LittleEndian.PutUint16(b[dataData:], historyMark)
	binary.LittleEndian.PutUint16(b[dataData+2:], uint16(size))

	u.setHistoryRFA(lhdHisHead, RFA{VBN: head.VBN, Offset: dataData})
	binary.LittleEndian.PutUint16(u.data[lhdNumLUHRec:], 0xFFFF)
	binary.LittleEndian.PutUint16(u.data[lhdMaxLUHRec:], 0xFFFF)

	lib, err := u.Library()
	if err != nil {
		t.Fatal(err)
	}

	recs, err := lib.UpdateHistory()
	if !errors.Is(err, ErrBadHistory) {
		t.Errorf("UpdateHistory: %d records, %v", len(recs), err)
	}

	if len(recs)*blockSize > len(u.data) {
		t.Errorf("%d records from a library of %d blocks", len(recs), u.blocks())
	}
}

// TestIndexLoop makes an index's root an upper-level block whose one entry
// points at itself.
func TestIndexLoop(t *testing.T) {
	t.Parallel()

	u, err := NewUpdater(UpdateOptions{Type: TypeText, KeyLength: 31, Indexes: 1, Entries: 96})
	if err != nil {
		t.Fatal(err)
	}

	rfa, _ := u.PutRecord([]byte("A"))
	u.PutEnd()

	if err := u.InsertKey(0, []byte("A"), rfa); err != nil {
		t.Fatal(err)
	}

	d, _ := u.index(0)
	root := le32(d, 4)
	b := u.block(root)
	binary.LittleEndian.PutUint32(b[indexEntries:], root)
	binary.LittleEndian.PutUint16(b[indexEntries+4:], rfaIndex)

	if _, ok := u.Lookup(0, []byte("Z")); ok {
		t.Error("Lookup found a key")
	}

	before := bytes.Clone(u.data)

	if err := u.InsertKey(0, []byte("Z"), rfa); !errors.Is(err, ErrChainLoop) {
		t.Errorf("InsertKey: %v", err)
	}

	if !bytes.Equal(before, u.data) {
		t.Error("InsertKey changed the library")
	}

	if err := u.DeleteKey(0, []byte("Z")); !errors.Is(err, ErrChainLoop) {
		t.Errorf("DeleteKey: %v", err)
	}

	// Pointing the entry out of the file is no better.
	binary.LittleEndian.PutUint32(b[indexEntries:], 0xFFFFFF00)

	if err := u.InsertKey(0, []byte("Z"), rfa); !errors.Is(err, ErrPastEOF) {
		t.Errorf("InsertKey out of the file: %v", err)
	}
}

// TestForgedNextVBN: a header's next VBN far past the file's end doesn't grow
// the file to it.
func TestForgedNextVBN(t *testing.T) {
	t.Parallel()

	u, err := NewUpdater(UpdateOptions{Type: TypeText, KeyLength: 31, Indexes: 1, Entries: 96})
	if err != nil {
		t.Fatal(err)
	}

	for _, next := range []uint32{0, 1, 0xFFFFFF00} {
		blocks := u.blocks()
		u.setHdr(lhdNextVBN, next)

		v := u.newBlock()
		if v != blocks+1 || u.blocks() != blocks+1 {
			t.Errorf("next VBN %d: took block %d, the file %d blocks (was %d)", next, v, u.blocks(), blocks)
		}
	}
}
