// Command mkfixtures writes bck201's fixture reel, fixtures/damaged.tap
// (README.md): a copy of tp197's vax/saveset.tap, which VMS 7.1's
// BACKUP wrote, with one byte changed inside the second block of its
// first save set, TP197.BCK. The record's error flag is left clear,
// since simh stops when VMS reads a flagged record (testdata/simh's
// tqflag): the damage is for BACKUP's own checks to find, the block's
// CRC, and for its XOR group to repair.
//
// It reads the reel by TAPE-FORMAT.md's layout (a 32-bit little-endian
// length word, the record, a pad byte if the length is odd, the length
// again; a zero word is a tape mark), without govax's tapeimage
// package, so that the fixture doesn't depend on the code it tests.
//
//	go run ./testdata/bck201/mkfixtures
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

// damagedRecord is the record changed, counted from 0 among the reel's
// records (tape marks not counted): VOL1, HDR1, and HDR2 are 0 to 2,
// and TP197.BCK's blocks are 3 to 5 (two data blocks, then their XOR
// block), so 4 is the second data block, which holds TP197B.BIN's data.
const damagedRecord = 4

// damagedOffset is the byte changed, from the record's start: past the
// 256-byte block header and the file's attribute record, inside the
// counting pattern of TP197B.BIN's first virtual block.
const damagedOffset = 1000

func main() {
	dir := filepath.Join("testdata", "bck201")

	reel, err := os.ReadFile(filepath.Join("testdata", "tp197", "vax", "saveset.tap"))
	if err != nil {
		fail(err)
	}

	at, record := 0, 0

	for at+4 <= len(reel) {
		n := int(binary.LittleEndian.Uint32(reel[at:]))

		if n == 0 { // a tape mark
			at += 4

			continue
		}

		if n == 0xFFFFFFFF { // the end of medium
			break
		}

		size := n & 0x00FFFFFF
		if n&0x80000000 != 0 {
			fail(fmt.Errorf("record %d has the error flag", record))
		}

		if record == damagedRecord {
			if size != 8192 {
				fail(fmt.Errorf("record %d is %d bytes, not a save set block of 8192", record, size))
			}

			reel[at+4+damagedOffset] ^= 0xFF

			break
		}

		at += 4 + size + size&1 + 4
		record++
	}

	if record != damagedRecord {
		fail(fmt.Errorf("the reel has no record %d", damagedRecord))
	}

	out := filepath.Join(dir, "fixtures", "damaged.tap")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fail(err)
	}

	if err := os.WriteFile(out, reel, 0o644); err != nil {
		fail(err)
	}

	fmt.Printf("%s: record %d, byte %d changed\n", out, damagedRecord, damagedOffset)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mkfixtures:", err)
	os.Exit(1)
}
