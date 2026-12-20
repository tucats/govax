// Package tapeimage reads and writes tape images in the SIMH format, the
// ".tap" files simh's tape drives use (docs/planning/TAPE-FORMAT.md, a
// clean-room specification; docs/planning/PHASE-197 - tapes plan and
// containers.md, subtask 2). A govax tape drive holds one of these files
// the way a disk drive holds a container, and everything govax does to a
// tape ends up here, as records and tape marks in the file.
//
// # What a tape is, for a reader new to tapes
//
// A magnetic tape is a long ribbon read and written in one direction,
// like a cassette. Data goes on it in *records* (also called blocks):
// each write puts down one record of however many bytes it was given,
// and each read takes back one whole record. Between records the drive
// leaves a short blank gap. A *tape mark* is a special short pattern the
// drive can write and recognize; software uses tape marks to separate
// files, and two in a row conventionally mean "nothing more is
// recorded here" (the logical end of the tape). The drive knows where
// the tape begins (BOT, the beginning-of-tape marker) and, near the
// physical end, gives a warning (EOT, end of tape) so software can stop
// writing in time and continue on another reel.
//
// A drive has no addresses, only a *position*: the next read or write
// happens where the last one stopped. The drive can also rewind to BOT,
// and space forward or backward over records or over whole files
// (up to the next tape mark) without reading their data.
//
// # The file
//
// A .tap file is that ribbon laid out as bytes. Offset 0 is BOT; the end
// of the file is the end of what was ever recorded. All the bookkeeping
// words are 32-bit little-endian, on every host:
//
//	data record:  [len] [data: n bytes] [pad: 1 byte if n is odd] [len]
//	tape mark:    00000000
//	end of medium marker:  FFFFFFFF (reading forward stops before it)
//	erase gap:    FFFFFFFE (repeated; skipped when read)
//
// A record's length word holds its byte count n in bits 23:0 (never 0),
// zero in bits 30:24, and in bit 31 a flag saying the record was
// recorded with an error. The same word is written before and after the
// data so the record can be read backward too. Odd records are padded to
// an even size (the pad byte isn't counted in n and is written 0).
//
// # The position and the end of data
//
// A Tape's position is a byte offset in the file, as simh models it, so
// that after the same operations govax and simh are at the same place
// in the same bytes. Writing in the middle of a tape doesn't shorten the
// file: the old bytes after the last object written stay where they were,
// as simh leaves them (TAPE-FORMAT.md §5; Phase 197, Decision 2). To keep
// such a stale tail from being read as data, Open first scans the image
// from BOT (the attach scan) and remembers where its good data ends: at
// the first end-of-medium marker, the end of the file, or the first object
// that isn't well-formed. A forward read at or past that end reports end
// of medium. A write that ends beyond it moves it.
//
// # What this package doesn't know
//
// Nothing of labels, files, or VMS: those are layers above, which see a
// tape only through a Tape's operations. The package imports nothing of
// govax's (TestLeaf), so its tests, and `govax tape`, use it alone. Its
// statuses are its own (Status); the tape driver turns them into VMS's.
//
// # Reading robustly, writing conservatively
//
// The reader accepts everything the format allows: erase gaps and both
// kinds of half-gap (a gap word cut in two by a record of odd size
// written over it), records carrying the error flag, a partial word at
// the end of the file (read as end of medium). It checks each record's
// trailing length against its leading one, and refuses a length that runs
// past the end of the file before allocating anything, so a damaged or
// hostile image costs no more memory than its own size. The writer only
// ever writes records (pad byte 0), tape marks, and end-of-medium markers.
package tapeimage
