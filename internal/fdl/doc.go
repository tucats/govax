// Package fdl parses the File Definition Language (FDL), the text in which VMS
// describes a file: its organization, record format, areas, and keys.
//
// A program normally describes a new file by filling in control blocks. FDL is
// the alternative for a person. It is described in the Record Management
// Utilities Reference Manual, and a small example is:
//
//	FILE
//	        ORGANIZATION     indexed
//	RECORD
//	        FORMAT           variable
//	        SIZE             80
//	KEY 0
//	        SEG0_POSITION    0
//	        SEG0_LENGTH      8
//
// # Scope
//
// [Parse] converts the text to a [Definition] and a list of [Message] values,
// which are the messages that the VMS parser would write. The package does
// nothing else. The other parts of FDL support are elsewhere:
//
//   - The CreateFDL method of the Session type in internal/rms creates a file
//     from a Definition.
//   - CREATE/FDL and CONVERT/FDL are in internal/dclcmd (createfdl.go and
//     convert.go). They show the messages. An error means that no file is
//     created. A warning does not prevent it. [Failed] distinguishes the two.
//   - ANALYZE/RMS_FILE/FDL, which writes FDL for an existing file, is in
//     internal/anl/rmsfile.go.
//
// # Language
//
// An FDL file is a list of statements. A statement occupies one line, or
// several statements share a line and are separated by semicolons. An
// exclamation point starts a comment that ends with the line. Neither character
// has this meaning inside a quoted string.
//
// A statement is a keyword and usually a value. A primary attribute (FILE, or
// KEY 0) starts a section. The secondary attributes that follow (ALLOCATION 6)
// belong to that section. A keyword, or a value that is a keyword, may be
// abbreviated to any unique leading part, in upper or lower case.
//
// # Faults
//
// The rules below are the observed behavior of the VMS 7.1 parser. They come
// from sections C2 to C4 of the probe testdata/idx88/idx88c.com, and are not in
// the manual:
//
//   - A statement that is not a secondary attribute of the current section is
//     read as a primary attribute. An unknown secondary attribute, one before
//     any primary attribute, and one after a refused primary attribute are
//     therefore all UNPRIKW, an error. The message shows the keyword, which is
//     cut after its first digits, so that SEG0_LENGTH appears as SEG0.
//   - Numbered primary attributes must be in order from 0. A first KEY 1, or a
//     KEY 2 after KEY 0, is OUTORDER, an error. A primary attribute that lacks
//     its number is VALPRI, a warning, but it is refused all the same. The
//     next primary attribute after a refused one adds NULLPRI.
//   - A repeated primary attribute is NOQUAL, a warning, and its secondary
//     attributes are added to the first one. A repeated secondary attribute is
//     MULSEC, and its last value is used.
//   - A value that is not one of the permitted keywords is UNQUAKW. An
//     ambiguous abbreviation of a value or a secondary attribute is ABKW. A
//     missing value is NOQUAL, and an invalid date is INVDATIM. These are
//     warnings, and the attribute keeps its default. An invalid protection is
//     SYNTAX, an error.
//   - A string without a closing quotation mark ends with the line. Primary
//     attributes may come in any order, so RECORD may precede FILE.
//
// # Code organization
//
//   - table.go: the table of attributes, with the type of value that each one
//     accepts.
//   - parse.go: the statements and the rules above.
//   - definition.go: Definition and its [Section] values.
//   - messages.go: the messages and their text.
//
// To support another attribute, add it to the table in table.go, and then use
// it in internal/rms/fdlcreate.go.
//
// # Testing
//
// TestMessages and TestValues hold the cases of the probe, and
// TestEveryKeywordResolves checks the table. TestIdx88CCreateOracle, in
// internal/console, creates files from the FDL of the probe and compares the
// results with those of VMS.
//
// For the probe results, see docs/planning/PHASE-88 - keyed index files.md.
package fdl
