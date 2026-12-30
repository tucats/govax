// Package message is the VMS Message utility: it compiles a message source
// file into the symbols and the message section of an object module.
//
// The package is plain Go. It knows nothing of the VAX, of DCL, or of files:
// its caller (dclcmd's MESSAGE command, or govax's own build of a run-time
// library) reads the sources and writes what the package returns.
//
// # The source language
//
// A message source file defines the messages of one or more facilities. A
// facility is a product or a library, and each of its messages has a
// 32-bit condition value that a routine returns or signals:
//
//	.TITLE     JSONMSG The JSON library's messages
//	.FACILITY  JSON,2041 /PREFIX=JSON$_
//	.SEVERITY  ERROR
//	SYNTAX     <syntax error at line !UL>/FAO_COUNT=1
//	TOODEEP    <the text is nested too deeply>
//	.END
//
// Each definition makes a global symbol (JSON$_SYNTAX) whose value is built
// from the facility's number, the message's number within the facility, and
// its severity, and a record in the message section with the text.
//
// The language is that of DIGITAL's OpenVMS Command Definition, Librarian,
// and Message Utilities Manual (1993), part 3. Where the manual leaves a
// rule open, the package follows what VMS 7.1's MESSAGE did with the sources
// of Phase 214's probe (testdata/msg214): the tests compare the symbols, the
// section, and the diagnostics of every one of those sources with VMS's.
//
// # A condition value
//
//	 31  28 27        16 15 14            3 2   0
//	+------+------------+--+---------------+-----+
//	| ctrl |  facility  |FS|    message    | sev |
//	+------+------------+--+---------------+-----+
//
// The severity is 0 warning, 1 success, 2 error, 3 informational, and 4
// severe. FS, the facility-specific bit, is set unless the facility was
// declared /SHARED. Bit 27, the top bit of the facility field, is the
// customer bit: it is set unless the facility was declared /SYSTEM, which
// keeps a customer's facility numbers apart from DIGITAL's.
//
// # Code organization
//
//   - compile.go: [Compile], [Source], and [Result], what a compilation
//     gives back.
//   - scan.go: lines, tokens, and the positions that diagnostics name.
//   - statement.go: each statement of the language.
//   - expr.go: expressions.
//   - diagnostic.go: the utility's own messages, with VMS's values.
//   - section/: the bytes of a message section (a package of its own, which
//     the image activator shares).
package message
