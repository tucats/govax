// Package ansilabel reads and writes the labels on an ANSI-labeled magnetic
// tape, in the form that VMS uses.
//
// The package converts between the 80 bytes of a label and a Go value with
// named fields. It does nothing else. The meaning of a label to a volume, a
// mount, or a file belongs to its callers: internal/rms, the tape functions of
// internal/corevms, the tape commands of internal/dclcmd, internal/tapehost,
// and internal/vault.
//
// # Tape labels
//
// A tape has no directory. To let a program find a file by name, the ANSI
// standard for labeled tapes (X3.27) puts short records, called labels, around
// every file. Header labels before the data give the name of the file and the
// layout of its records. Trailer labels after the data repeat the header
// labels and add the number of blocks. A volume label at the start of the tape
// gives the name of the tape itself. Every label is one 80-byte record of
// printable ASCII. A tape mark, which is a special pattern that the drive
// recognizes, separates labels from data (TM below):
//
//	VOL1 [VOL2] HDR1 HDR2 [HDR3 HDR4] TM  data...  TM EOF1 EOF2 [EOF3 EOF4] TM
//	            HDR1 HDR2 [HDR3 HDR4] TM  data...  TM EOF1 EOF2 [EOF3 EOF4] TM TM
//
// Two tape marks after the trailer labels of the last file mark the logical
// end of the volume. If a file does not fit on one reel, its data on that reel
// ends with EOV (end-of-volume) trailer labels in place of the EOF labels, and
// the file continues in another file section on the next reel.
//
// # Label types
//
// Each type of label has a Go type:
//
//   - VOL1 ([Volume1]) holds the six-character name of the volume, an
//     accessibility character, and an owner identifier.
//   - VOL2 ([Volume2]) is specific to VMS. It holds the user identification
//     code (UIC) of the owner, and the read and write access of the group and
//     the world. VMS writes it only when the volume was given a protection.
//   - HDR1 ([Header1]) holds the first 17 characters of the file name, the
//     name of the volume set, the section and sequence numbers of the file,
//     its version, and its creation and expiration dates. In a trailer it also
//     holds the block count.
//   - HDR2 ([Header2]) holds the record format, the block and record lengths,
//     and the carriage control.
//   - HDR3 ([Header3]) is specific to VMS. It holds the 32 bytes of RMS record
//     attributes, written in hexadecimal.
//   - HDR4 ([Header4]) is specific to VMS. It holds the rest of a name that is
//     longer than 17 characters.
//
// The trailer labels EOF1 to EOF4 and EOV1 to EOV4 have the layout of the
// header labels, so the same types represent them. The [Kind] field of a value
// distinguishes a header from the two forms of trailer.
//
// # Code organization
//
//   - label.go: [Parse], which selects the type of a record, [Identify], and
//     the [Label] interface.
//   - volume.go: VOL1 and VOL2.
//   - header.go: HDR1 to HDR4 and their trailers.
//   - date.go: the six-character dates, a year and a day number.
//   - name.go: file names. [SplitName] and [JoinName] divide a name between
//     HDR1 and HDR4. [ParseFileSpec] reads a file specification that a user
//     typed, including a quoted ANSI name such as "A/B*C". [Generation] and
//     [Version] convert between a VMS version number and the two ANSI fields
//     that carry it.
//
// # Sources of the layouts
//
// The Guide to OpenVMS File Applications describes the fields of the labels
// and their meanings, but it does not give every position. Tapes that VMS 7.1
// wrote supply the rest: testdata/tp197 for most of the layouts, and
// testdata/ans199b for VOL2 and the other labels of a protected volume. When a
// layout is in doubt, those reels are the authority.
//
// # Robustness
//
// A tape may have been written anywhere, so a label is untrusted input. Parse
// accepts only a record of exactly 80 bytes. Every field is read from a fixed
// position, and a number is read digit by digit, with a blank field read as 0.
// A damaged label therefore produces an error. It cannot cause a panic or an
// allocation larger than the record. New parsing code must keep this property,
// and FuzzParse and FuzzFileSpec test it.
//
// # Testing
//
// TestReelsRoundTrip parses every label on two reels that VMS wrote
// (testdata/tp197) and checks that formatting each one again produces the same
// 80 bytes. TestVolume2 does the same for VOL2 labels.
//
// The package imports no other govax package outside its tests, and TestLeaf
// enforces this.
//
// For more, see docs/USING-TAPES.md and docs/planning/PHASE-199 - ANSI tape
// volumes.md.
package ansilabel
