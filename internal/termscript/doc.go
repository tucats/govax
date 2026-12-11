// Package termscript scripts a terminal session: it types a script's keys
// at a session, waits for the output the script expects, and writes
// everything the session sends to a capture that a person can read
// (docs/planning/PHASE-165 - terminal scripts.md).
//
// It is a leaf package: it knows nothing of the console, of corevms, or of
// the machine. cmd/govax (the --script option) and internal/multitest
// (Go tests) give it a session to drive.
//
// # The key notation
//
// A script's strings and a capture's output are written in one notation
// (notation.go, the phase doc's Decision 4), so that output can be copied
// from a capture into a script:
//
//   - a printable ASCII character (space to "~") stands for itself,
//     except "<", which is written <LT>;
//   - any other byte is a name in angle brackets: the ASCII names of the
//     control characters (<NUL> ... <ESC> ... <US>), <DEL>, <CSI> and
//     <SS3> for the 8-bit bytes 0x9B and 0x8F, and <xHH> for any other
//     byte from 0x80 up.
//
// A script may also write a control character as <^Z> (Ctrl/Z) and the
// like, any byte as <xHH>, a space as <SP>, and <$1> to <$9> for the
// groups of the last WAIT MATCH. Names are case-blind. A capture always
// writes the ASCII names, in capitals.
//
// An escape sequence has no name of its own: it is <ESC> and the
// characters after it, such as <ESC>[24;1H, exactly as sent.
//
// # The capture
//
// A full-screen program's output has few line ends, so a capture
// (capture.go) makes its own line breaks and records which breaks are
// real. Each line starts with a tag and a space:
//
//	|  output that the session ended with CR LF (the CR LF isn't shown)
//	:  output that the capture broke, with nothing between this line
//	   and the next
//	#  a script event: a statement, a message, a failure, a screen
//
// The capture breaks a line before an escape sequence that moves the
// cursor or erases, after a lone <LF>, when a line reaches CaptureWidth
// characters of notation, and where a script event comes. A space at the
// very end of an output line is written <SP>, so that an editor that
// strips trailing blanks can't change the capture.
//
// With these rules a capture loses nothing: DecodeCapture gives back the
// exact bytes the session sent (the "#" lines are left out).
//
// # Scripts and the engine
//
// Parse (script.go) reads a script into Statements, each tied to a row of
// the statement table: its words, its arguments, its qualifiers, and the
// Session method that carries it out. A Session (session.go) drives a
// Terminal (terminal.go): before each statement it takes the output the
// Terminal holds that it hasn't seen (Pump), feeding it to a vtscreen
// screen, to the capture, and to an operator's terminal, and typing back
// any answer the screen gives. Script.Run calls the methods in turn; a Go
// test may call them itself. Every WAIT and EXPECT that isn't met is a
// Failure, with its line and a reason, in the capture and the Result.
package termscript
