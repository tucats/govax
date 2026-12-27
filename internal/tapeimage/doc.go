// Package tapeimage reads and writes tape images in the SIMH format, the ".tap"
// files that the tape drives of the simh simulator use. A govax tape drive
// holds one of these files as a disk drive holds a container. Everything that
// govax does to a tape becomes records and tape marks in such a file.
//
// The format is specified in docs/planning/TAPE-FORMAT.md, a clean-room
// document. Its author described the behavior of simh in independent words, so
// that nobody who works on govax needs to read the source code of simh. Do not
// consult that source when you change this package. If the document leaves a
// question open, answer it with an experiment on simh itself.
//
// # Magnetic tape
//
// A magnetic tape is a long ribbon that is written in one direction, like a
// cassette. Data is stored on it in records, which are also called blocks.
// Each write creates one record of any size, and each read returns one whole
// record. The drive leaves a short blank gap between records.
//
// A tape mark is a special short pattern that the drive can write and
// recognize. Software uses tape marks to separate files. By convention, two
// tape marks in a row are the logical end of the tape, after which nothing
// more is recorded.
//
// The drive recognizes the beginning of the tape (BOT). Near the physical end,
// it gives a warning (EOT, end of tape), so that software can stop in time and
// continue on another reel.
//
// A drive has no addresses, only a position. The next read or write happens
// where the last one stopped. The drive can rewind to BOT, and it can space
// forward or backward over records, or over whole files up to the next tape
// mark, without returning their data.
//
// # File format
//
// A .tap file is that ribbon as a sequence of bytes. Offset 0 is BOT. The
// words that frame the data are 32-bit little-endian integers on every host:
//
//	data record:           [len] [data: n bytes] [pad: 1 byte if n is odd] [len]
//	tape mark:             00000000
//	end-of-medium marker:  FFFFFFFF  (a forward read stops before it)
//	erase gap:             FFFFFFFE  (repeated, and skipped by a read)
//
// Bits 23:0 of a length word hold the byte count n, which is never 0. Bits
// 30:24 are zero. Bit 31 is set when the record was recorded with an error.
// The same word appears before and after the data, so that the record can be
// read backward too. The pad byte is not included in n.
//
// # Position and end of data
//
// The position of a [Tape] is a byte offset in the file, as it is in simh. The
// same operations therefore leave govax and simh at the same place in the same
// bytes.
//
// A write in the middle of a tape does not shorten the file. The old bytes
// after the new object stay where they were, as they do in simh. Such leftover
// bytes must not be read as data. [Open] therefore scans the image from BOT
// and records where the good data ends: at the first end-of-medium marker, at
// the first object that is not well formed, or at the end of the file. A
// forward read at or past that point reports the end of the medium. A write
// that ends beyond it moves it.
//
// An operation that finds an invalid record may be unable to work out where
// the record ends, and then it leaves the position unchanged.
// [Tape.PositionNotUpdated] reports this case. The next operation, if it
// spaces back over one record, is then skipped, because the tape is already at
// the start of the record. This makes the usual sequence of read, error,
// backspace, and retry work.
//
// # Capacity
//
// Nothing in the file gives the length of the tape or its write protection.
// The caller supplies both in [Options]. A tape at or past its capacity is at
// EOT, and writes still succeed there, as on a real drive. They fail at
// [Tape.PhysicalEnd], a tenth of the capacity later (1 MiB at least). That
// limit is a security control. Without it, a program that ignored EOT could
// fill the disk of the host (docs/SECURITY.md, S3-2). A tape with no capacity
// has neither limit.
//
// # Results of an operation
//
// An operation returns a [Status] and a Go error. The Status describes the
// tape, for example a tape mark or the end of the medium. The error describes
// a failure of the host file. The tape driver (internal/corevms) converts a
// Status to a VMS condition value.
//
// # Code organization
//
//   - tape.go: [Tape] and its operations.
//   - walk.go: [Walk], which visits every object of an image and which Open
//     uses for its scan, and [Buffer], an image in memory.
//   - words.go: the words of the format and their tests.
//
// The package knows nothing about labels, files, or VMS. Those are layers
// above it: internal/ansilabel holds the labels, and internal/rms holds the
// drives and the files. The other users are internal/containerkind,
// internal/vault, and the "govax tape" command. The package imports no other
// govax package, and TestLeaf enforces this.
//
// # Robustness
//
// An image is untrusted input. The reader accepts everything that the format
// allows: erase gaps, both kinds of half-gap (a gap word that a record of odd
// size cut in two), records that carry the error flag, and a partial word at
// the end of the file. It compares the two length words of each record. It
// refuses a length that runs past the end of the file before it allocates
// memory, so a hostile image costs no more memory than its own size. FuzzTape
// tests this.
//
// The writer is stricter than the reader. It writes only records, tape marks,
// and end-of-medium markers.
//
// For the drives, see docs/USING-TAPES.md and docs/planning/PHASE-197 - tapes
// plan and containers.md.
package tapeimage
