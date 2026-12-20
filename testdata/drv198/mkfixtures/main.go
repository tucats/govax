// Command mkfixtures writes drv198's fixture odd.tap (README.md), a
// reel with what VMS's own writes never leave on a tape: noise blocks,
// a record flagged as bad, and records longer than a TQ reads. It writes
// the simh .tap layout of docs/planning/TAPE-FORMAT.md directly, not
// through govax's tapeimage, so that the fixture doesn't depend on the
// code it tests.
//
// Run it from the repository's top:
//
//	go run ./testdata/drv198/mkfixtures
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
)

// errorFlag is bit 31 of a record's length words: the record was
// recorded with an error (TAPE-FORMAT.md, section 3).
const errorFlag = 0x80000000

// reel collects a tape image's bytes.
type reel struct{ b []byte }

// word appends one 32-bit little-endian word.
func (r *reel) word(v uint32) {
	r.b = binary.LittleEndian.AppendUint32(r.b, v)
}

// record appends a data record of n bytes, byte i being seed + i, with
// flags (0, or errorFlag) in both length words. An odd length gets the
// pad byte, 0.
func (r *reel) record(n int, seed byte, flags uint32) {
	r.word(uint32(n) | flags)
	for i := 0; i < n; i++ {
		r.b = append(r.b, seed+byte(i))
	}

	if n%2 == 1 {
		r.b = append(r.b, 0)
	}

	r.word(uint32(n) | flags)
}

// tapeMark appends a tape mark.
func (r *reel) tapeMark() { r.word(0) }

func main() {
	var r reel

	// File 1: ordinary records with noise blocks among them, and a record
	// flagged as bad.
	r.record(80, 0x00, 0)          // record 1
	r.record(8, 0xE0, 0)           // a noise block: under 14 bytes
	r.record(100, 0x40, 0)         // record 2
	r.record(1, 0xF0, 0)           // a noise block of 1 byte (padded)
	r.record(512, 0x80, errorFlag) // record 3, flagged
	r.record(60, 0x10, 0)          // record 4
	r.tapeMark()

	// File 2: a record longer than the TQ reads (65,536 bytes is the
	// most), then an ordinary one.
	r.record(70000, 0x00, 0) // record 5
	r.record(20, 0x30, 0)    // record 6
	r.tapeMark()

	// File 3: the longest record a $QIO's word of length can ask for,
	// and the longest the TQ reads, one byte more.
	r.record(65535, 0x05, 0) // record 7
	r.record(65536, 0x06, 0) // record 8
	r.tapeMark()
	r.tapeMark()

	// The end of the data: nothing follows, as on a reel VMS wrote.
	path := filepath.Join("testdata", "drv198", "fixtures", "odd.tap")
	if err := os.WriteFile(path, r.b, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("%s: %d bytes\n", path, len(r.b))
}
