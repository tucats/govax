// Package backup reads and writes the save sets of the VMS BACKUP utility.
//
// A save set is one file that holds copies of many files, with their names,
// protection, dates, and structure. It plays the part that a tar archive plays
// on Unix. The format is meant for tape, so it can detect and repair damage.
//
// This package knows only the format. It converts between bytes and Go values,
// and knows nothing of volumes, RMS, or DCL. The BACKUP command is in
// internal/dclcmd (backup.go and the files whose names start with backup). The
// parts that read and create the files of a volume are in internal/rms.
//
// # Format
//
// A save set is a sequence of blocks. All its blocks have the same size, from
// 2,048 to 65,535 bytes:
//
//	+--------------+---------+---------+-----+--------+
//	| block header | record  | record  | ... | null   |
//	| 256 bytes    |         |         |     | record |
//	+--------------+---------+---------+-----+--------+
//
// The block header has the block number, the name of the save set, and the
// file that was being saved (block.go). A CRC-16 checksum guards the header. A
// CRC-32 checksum guards the whole block if the save set was written with /CRC
// (crc.go).
//
// Each record has a 16-byte header, which includes its type, and a body
// (record.go). A null record fills the rest of a block. The first block starts
// with the summary, which describes the command that wrote the save set. Then
// each file has a record of attributes, and records with runs of its blocks.
// The summary and the attributes are lists of typed values, which attributes.go
// decodes into [Summary] and [Attributes].
//
// After every group of blocks, ten by default, comes a redundancy block, the
// exclusive OR of the blocks in the group. With it, one damaged block in the
// group can be computed from the others.
//
// Special kinds of save set add record types of their own:
//
//   - An image save set (BACKUP/IMAGE) holds a whole volume. It also has the
//     parameters of the volume and a table of its file identifiers, so that a
//     restore can recreate it (volsummary.go).
//   - A physical save set (BACKUP/PHYSICAL) holds the raw blocks of a disk and
//     no files (physical.go).
//
// A journal (BACKUP/JOURNAL) is not a save set. It is a separate file that
// lists what each save wrote, in a format of its own (journal.go).
//
// # Reading
//
// [Read] takes an io.ReaderAt, so a save set can be a file on a volume, a file
// on the host, or bytes in memory. [ReadVolumes] reads a save set that
// continues over several tape reels. The result is a [SaveSet], with its
// summary and its files. The reader always checks the header of a block, and
// checks the data only if Options.CheckCRC is set. It repairs what the
// redundancy blocks allow, and reports the blocks that it recovered and lost.
//
// A save set can come from anywhere, so nothing in it can be trusted. Check
// every size and count before using it. A forged size must not make govax
// allocate a huge amount of memory (TestForgedFileSize).
//
// # Writing
//
// [NewWriter] starts a save set with its summary, [Writer.AddFile] adds each
// file, and [Writer.Close] writes the last block and its redundancy. The
// Writer fills blocks as BACKUP on VMS does, and the tests require the same
// bytes. The size and order of what it writes therefore matter even where the
// format would allow something else.
//
// On tape a save set can be larger than a reel. If the Volumes field of a
// Writer is set, the Writer asks after each block whether the volume is full
// ([VolumeOutput]). If so, it calls NextVolume and continues there. The code in
// internal/dclcmd/backupvolumes.go handles the reels themselves.
//
// All times are VMS times, a count of 100-nanosecond units since 17 November
// 1858.
//
// # Testing
//
// The format was learned from save sets that VMS 7.1 wrote. They are in
// testdata/backup69, testdata/bck201 (tapes), and testdata/inc202 (image,
// physical, and journal files). TestRewriteVAXSaveSets reads those save sets,
// writes them again, and compares the bytes. TestImageRecordsAsVMS,
// TestPhysicalWriterAsVMS, and TestJournalAsVMS do the same for the other
// formats. FuzzRead, FuzzRecords, and FuzzReadJournal look for input that
// makes a reader fail.
//
// Further reading: docs/planning/PHASE-69 - backup save sets.md has the format
// in detail (Part A). docs/planning/PHASE-201 - BACKUP on tape.md and
// docs/planning/PHASE-202 - image and incremental backup.md cover the rest.
package backup
