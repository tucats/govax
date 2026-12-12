// Package termscript scripts a terminal session: it types a script's keys
// at a session, waits for the output the script expects, and writes
// everything the session sends to a capture that a person can read
// (docs/planning/PHASE-165 - terminal scripts.md).
//
// It knows nothing of the console, of corevms, or of the machine: it
// imports only vtscreen and hostpty, both leaves. cmd/govax (the --script
// option) and internal/multitest (Go tests) give it a session to drive,
// and HostTerminal is a host program on a pseudo-terminal (the script
// subcommand).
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
//
// # A byte's way from the line to the capture
//
// The session's line keeps every byte it has been sent; a Terminal's
// Output returns them all, and Changed signals when there may be more.
// Pump takes the bytes it hasn't seen into raw, the session's own copy,
// and feeds them, one at a time, to the screen model, so that the
// answer to a question the program asks (a cursor position report, say)
// is typed back at once and noted right after the question. A copy goes
// to the operator's terminal (Options.Watch).
//
// The capture is written behind: flushTo writes raw into the
// CaptureWriter only up to the point where the next event goes, and an
// event (eventAt) flushes up to its own point first. That is how a WAIT
// is noted where it was met, after the output up to the end of its
// match, though more output may already have been taken. The
// CaptureWriter turns bytes into the notation and the tagged lines;
// while CAPTURE OFF holds, flushTo counts the bytes instead.
//
// # Waiting
//
// A WAIT loops: take the output, test, and if not met, wait on Changed,
// the timeout, or the run's Context (Ctrl/C). WAIT "text" and WAIT MATCH
// look only past the mark, the later of the last match's end and the
// point where keys were last typed, so old output can't meet a new wait.
// WAIT INPUT asks the Terminal's WaitingForInput: for a govax line,
// corevms.ScriptTerminal answers true when a read is armed, the line's
// output has drained, and the machine is idle, which is what makes a
// capture the same from run to run. Once a wait is met the output is
// taken again, so what drained in the meantime is on the screen and in
// the capture before the WAIT's note.
//
// # The Terminals
//
// corevms.ScriptTerminal drives a govax terminal line (the console under
// --script, a multitest user's line); HostTerminal (host.go), a host
// program on a pseudo-terminal; the tests here use a fake (fake_test.go).
// A Terminal that can't tell when the session waits for input answers
// false, and says so as an InputKnower, so WAIT INPUT fails at once and
// its scripts wait for text or WAIT QUIET. A Terminal that is a Resizer
// takes SET SIZE (a govax line's width and page, a pseudo-terminal's
// window), and the screen model is resized with it; one that isn't fails
// the statement. An Operator that is an Interactor can take the keyboard
// for INTERACT.
//
// # Adding a statement
//
// Write its Session method (session.go), starting it with begin so the
// output is taken and the statement noted; add a row to the statement
// table (script.go) with its words, arguments, qualifiers, and a run
// function calling the method; add it to TestKeywords and give it tests
// with the fake; and describe it in USERS-GUIDE.md's "Scripted sessions".
package termscript
