// Package sumslp implements SUMSLP, the VMS batch editor that applies files of
// line edits to a source file.
//
// Programmers at DIGITAL used it as patch is used on Unix. The original source
// stays unchanged, and each correction is a small update file. The user
// reaches it through two commands, EDIT/SUM and MACRO/UPDATE, which are in
// internal/dclcmd (sumslp.go and macroupdate.go). DIFFERENCES/SLP, in
// internal/diff, writes update files.
//
// The package is plain Go and knows nothing of RMS, DCL, or the machine. The
// caller reads the input file and the update files and passes their records to
// [Apply]. The [Result] has the lines of the output with their numbers, and
// the messages. [Listing] formats the listing.
//
// # An update file
//
// An update file has edit commands, and records to insert. The first character
// of a line decides which it is:
//
//	-locator1,locator2,/audit trail/;comment
//	        an edit command. With one locator, the records that follow are
//	        inserted after that line of the input. With two, they replace
//	        the lines from locator1 to locator2. If no records follow, the
//	        lines are deleted.
//	\       turns the audit trail off for the lines after it
//	%       turns the audit trail on again
//	/       ends the update file
//	<       the next character is ordinary text ("</" is a record that
//	        starts with a slash)
//
// Any other line is a record to insert. The audit trail is a short note, such
// as a name and a date, that the listing shows beside each inserted line. This
// example replaces line 5 and deletes lines 26 and 27:
//
//	-5,5
//	data line 5, revised
//	-26,27
//	/
//
// All line numbers are those of the original input, never those of the edited
// file. Several update files can therefore be merged and applied in one pass.
//
// # Parsing
//
// parse.go reads an update file. The parts of a command are positional, and
// blanks between them are ignored. A locator is a number, or "." for the
// current line, and an empty locator1 also means the current line. A number is
// a signed 16-bit word, so 99,999 becomes -31,073. An insert command with no
// records is no edit. It only changes the current line, or defines the audit
// trail.
//
// Three messages come from parsing:
//
//   - SLPSYNERR reports a bad command, such as one with a letter in a locator
//     or with locator2 below locator1. The command is not applied. The records
//     after it belong to the edit before it, or are inserted before line 1 if
//     there is none.
//   - PRMEOF reports a file without its final "/".
//   - EDOUTSEQ reports a command whose locator1 is not above that of the
//     command before it, or a first command with a negative locator.
//
// # The pass
//
// sumslp.go sorts the edits of all the files by locator1 and applies them
// while it reads the input once. If two edits have the same locator, the one
// from the later file comes first, and then the one from the later line of a
// file.
//
// The simple cases do what a reader expects. The rules for conflicts are
// these:
//
//   - An insert after line n writes line n first, if it is not yet written. If
//     the pass is already beyond n, the text goes at the current place. An
//     insert after a line beyond the end of the input is lost. An insert at a
//     negative locator goes after line 1. A range at 0 or below is an insert
//     before line 1.
//   - A replace or delete removes its lines at once, but stays open. Inserts
//     after the lines that it deleted are held. Its own text, and then theirs,
//     is written when the next edit lies beyond the range or the run ends.
//   - A range whose first line has been read already is dropped. If it starts
//     inside the open range, every insert that the open range holds is dropped
//     too.
//   - If the input ends inside a range, the range closes there and its text is
//     written. The input is then read once more from the start, and its lines
//     are numbered onward from the last number. Later edits can apply to those
//     lines by their new numbers.
//   - Edits that touch the same lines cause the message EDITSCLSH, which lists
//     them all. Ranges that are only adjacent do not.
//
// In the listing, an input line after deleted lines has "-n", where n is the
// number of deleted lines. Inserted lines are numbered ".1", ".2", and so on
// after each input line. An inserted line shows the audit trail that was in
// force at its edit. For an edit before any command defined a trail, that is
// the first trail of the file.
//
// These rules look strange, but they are the behavior of VMS 7.1. Several were
// settled by a single case of the probe, which the comments in sumslp.go name.
// The probe did not settle the following cases, and the behavior is a choice
// of govax (TestMergeChoices):
//
//   - The locator "." after a replace is its locator2.
//   - A range that starts two or more lines beyond the end of the input is
//     lost.
//   - EDOUTSEQ for an edit that was dropped or held is listed when the pass
//     reaches the edit.
//   - PRMEOF has no line number.
//   - A range that is open at the second end of the input closes there.
//
// # Records
//
// Every byte of a record passes through unchanged, including control
// characters, tabs, and trailing blanks. A record can have up to 255 bytes
// ([MaxRecord]). If an update file has a longer record, the command reports
// READERR and applies none of the edits of that file. A longer record in the
// input stops the pass there. The output keeps what came before it, and
// Result.Long is the length of that record, which the command reports.
//
// With /HEADER each output record has a 12-byte header ([Result.Headed]). It
// has a word with the number of the input line (0 for an inserted line), a
// word with the number of an inserted line or the count of deleted lines, and
// 8 bytes of the audit trail.
//
// # The listing
//
// A page has 60 lines: two heading lines, a blank line, and 57 lines of the
// file (listing.go). Each line of the file has a field of 16 columns for the
// audit trail or the count of deleted lines, the line number in 7 columns, a
// blank, and the record, cut at 255 bytes in all. The heading is written with
// the first line of a page, so an empty input has an empty listing.
//
// # Testing
//
// The probe in testdata/sum117 has update files with the output and listings
// of VMS 7.1. TestProbeOneFile and TestProbeMerged compare them with this
// package, and TestHeadedAsVMS compares the records of /HEADER.
// TestVMSScriptsRoundTrip applies the scripts of DIFFERENCES/SLP and checks
// that the result is the revised file. Names such as G05 in comments are cases
// of the probe.
//
// The design is in docs/planning/PHASE-117 - SUMSLP.md. Parts A.4 and A.5 have
// the results of the probe.
package sumslp
