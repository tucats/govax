// Package ansilabel reads and writes the labels of an ANSI-labeled
// magnetic tape, as VMS writes them (docs/planning/PHASE-199 - ANSI tape
// volumes.md, subtask 1).
//
// # What labels are, for a reader new to tapes
//
// A tape has no directory. To let a program find a file on it by name,
// the ANSI standard for labeled tapes (X3.27, "level 3") puts short
// records called labels around every file: before the file's data a set
// of header labels saying what the file is called and how its records
// are laid out, and after the data a matching set of trailer labels
// saying how many blocks it had. At the very start of the tape a volume
// label names the tape itself. Every label is one 80-byte record of
// printable ASCII, and tape marks separate labels from data:
//
//	VOL1 [VOL2] HDR1 HDR2 [HDR3 HDR4] TM  data...  TM EOF1 EOF2 [EOF3 EOF4] TM
//	            HDR1 HDR2 [HDR3 HDR4] TM  data...  TM EOF1 EOF2 [EOF3 EOF4] TM TM
//
// The two tape marks after the last file's trailer labels mark the
// logical end of the volume. A file that runs off the end of one reel
// ends there with EOV (end-of-volume) trailer labels instead of EOF ones,
// and goes on in a file section on the next reel.
//
// # The labels
//
//   - VOL1 (Volume1): the volume's six-character name, an accessibility
//     character, and an owner identifier.
//   - VOL2 (Volume2): VMS's own, the volume's owner UIC and the group's
//     and world's read and write access, written only when the volume
//     was given a protection.
//   - HDR1 (Header1): the first 17 characters of the file's name, the
//     volume set's name, the file's section and sequence numbers, its
//     version (as a generation and a generation version), its creation
//     and expiration dates, and, in the trailer, its block count.
//   - HDR2 (Header2): the record format, the block and record lengths,
//     and the carriage control.
//   - HDR3 (Header3): VMS's own, RMS's 32 bytes of record attributes
//     written in hexadecimal.
//   - HDR4 (Header4): VMS's own, the rest of a name longer than 17
//     characters.
//
// The trailer labels EOF1 to EOF4 and EOV1 to EOV4 are their header
// labels with another kind (Kind), so the same types carry them.
//
// # Where the layouts come from
//
// The File Applications guide (1.3.1) describes the labels' fields and
// their meanings but not every position; VMS 7.1's own tapes
// (testdata/tp197's reels) settle the positions, which are X3.27's, and
// the layouts of VMS's HDR3 and HDR4. VOL2's layout, and what a
// protected volume's VOL1 and HDR1 carry, are VMS 7.1's as
// testdata/ans199b's fourteen reels show them.
//
// # Reading robustly
//
// A label comes from a tape, which may have been written anywhere. Parse
// accepts only a record of exactly 80 bytes; every field is read from a
// fixed position within it, and numbers are read digit by digit (a blank
// field is 0), so a damaged label is an error and never a panic or an
// allocation larger than the record. The package imports nothing of
// govax's (TestLeaf); what a label means to a volume, a mount, or RMS is
// the callers'.
package ansilabel
