// Package section reads and writes message sections: the bytes in which the
// VMS Message utility stores the messages of a message source file.
//
// The package converts between those bytes and Go values. It does nothing
// else. Compiling a source is internal/message's work, putting a section in
// an image is the linker's, and finding the text of a condition value is
// internal/corevms's.
//
// # Messages on VMS
//
// A VMS routine reports its result as a 32-bit condition value. The value
// names a facility (the product or library that the routine belongs to), a
// message within the facility, and a severity. A message is the text that
// goes with a value, such as
//
//	%JSON-E-SYNTAX, syntax error at line !UL
//
// where JSON is the facility's name, E the severity, SYNTAX the message's
// identification, and the rest the text. The text may hold directives such
// as !UL, which the formatting service $FAO replaces with arguments.
//
// A programmer writes the messages of a facility in a message source file
// and compiles it with the MESSAGE command. The result is a message section,
// which the linker places in an image. When a program asks the $GETMSG
// service for the text of a value, VMS searches the message sections of the
// running image.
//
// # The format
//
// docs/planning/MESSAGE-FORMAT.md specifies the format. It was written from
// files that VMS 7.1's MESSAGE and LINK made from govax's own sources
// (testdata/msg214), because no manual gives it. In brief:
//
//   - A message section ([Section]) has a header, an index of the messages'
//     values for a binary search, a record for each message, and a table of
//     facility names. A section does not record a message's severity: that
//     comes from the value that $GETMSG is asked about.
//   - A pointer section ([Pointer]) holds the file specification of a
//     message file in place of messages.
//   - A vector precedes the sections in an image and lists them
//     ([ReadVector]).
//
// # Trust
//
// A section reaches govax in an image file that a user supplies, so the
// reader checks every size and offset against the bytes it was given, and
// refuses a section that fails a check ([ErrFormat]). [FuzzParse] holds the
// reader to that: no input may make it panic.
//
// # Code organization
//
//   - section.go: [Section], [Message], [Facility], and [Parse].
//   - encode.go: [Section.Bytes], the writer.
//   - pointer.go: [Pointer].
//   - vector.go: the vector, [ReadVector], and [Read].
//
// The package imports nothing of govax's (TestLeaf).
package section
