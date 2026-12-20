// Command mkfixtures writes drv198's fixtures odd.tap and long.tap
// (README.md), reels with what VMS's own writes never leave on a tape:
// noise blocks, and records longer than a TQ reads. It also writes
// testdata/simh/tqflag's flag.tap, a reel with a record flagged as bad.
// It writes the simh .tap layout of docs/planning/TAPE-FORMAT.md
// directly, not through govax's tapeimage, so that the fixtures don't
// depend on the code they test.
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
	// odd.tap: ordinary records with noise blocks among them.
	var odd reel
	odd.record(80, 0x00, 0)  // record 1
	odd.record(8, 0xE0, 0)   // a noise block: under 14 bytes
	odd.record(100, 0x40, 0) // record 2
	odd.record(1, 0xF0, 0)   // a noise block of 1 byte (padded)
	odd.record(60, 0x10, 0)  // record 3
	odd.tapeMark()
	odd.record(20, 0x30, 0) // record 4
	odd.tapeMark()
	odd.tapeMark()

	// long.tap: the longest record a $QIO's word of length can ask for,
	// the longest the TQ reads (one byte more), and a record longer than
	// that.
	var long reel
	long.record(65535, 0x05, 0) // record 1
	long.record(65536, 0x06, 0) // record 2
	long.tapeMark()
	long.record(70000, 0x00, 0) // record 3
	long.record(20, 0x30, 0)    // record 4
	long.tapeMark()
	long.tapeMark()

	// Neither reel has a record with the error flag: simh's TQ stops
	// the simulator when VMS reads one. flag.tap, for the reproducer in
	// testdata/simh/tqflag, has an ordinary record, a flagged one, and
	// two tape marks. The ends of the data are as on a reel VMS wrote:
	// nothing follows.
	var flag reel
	flag.record(80, 0x00, 0)
	flag.record(80, 0x80, errorFlag)
	flag.tapeMark()
	flag.tapeMark()

	write(filepath.Join("testdata", "drv198", "fixtures", "odd.tap"), odd.b)
	write(filepath.Join("testdata", "drv198", "fixtures", "long.tap"), long.b)
	write(filepath.Join("testdata", "simh", "tqflag", "flag.tap"), flag.b)
}

// write writes a fixture.
func write(path string, b []byte) {
	if err := os.WriteFile(path, b, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("%s: %d bytes\n", path, len(b))
}
