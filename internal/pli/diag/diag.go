// Package diag holds the PL/I compiler's diagnostic messages: the errors,
// warnings, and remarks it reports about a source program
// (docs/planning/PHASE-119 - PLI support.md, Decision 19).
//
// A compiler's messages are its user interface. A good one says what is
// wrong and where, and shows the line, so the programmer needn't hunt for
// it. Every pass of govax's PL/I compiler reports through this package, so
// messages look the same whichever pass found the problem:
//
//	%PLIG-E-UNDECLARED, the name COUNTR is used but never declared
//	  at line 14 of DUA1:[WORK]METRIC.PLI;1
//	        COUNTR = COUNTR + 1;
//	        ^
//
// The first line is in VMS's message form: the facility (PLIG, the
// compiler: VAX-11 PL/I's own facility name was PLIG, and the "G" is
// govax's too), a severity letter, an identifier, and the text. The second
// line says where; the last two quote the source line and point at the
// column the problem starts in.
//
// Each kind of message is an entry in one table (messages.go), keyed by
// its identifier, which fixes its severity and wording. A pass reports a
// message by naming its identifier and giving the arguments its text
// needs; it never writes message text of its own. That keeps the wording
// consistent and lets a test list every message the compiler can give.
//
// The compiler goes on after most errors, so that one compilation reports
// as many problems as it can, and ends with a summary of what it reported
// (Summary). Whether to write the MACRO file at the end is the List's
// question: only if nothing worse than a warning was reported, as MACRO
// writes no object file after an error.
package diag

import (
	"fmt"
	"strings"
)

// Severity is how serious a message is. VMS gives every status one of
// five severities; a compiler uses four of them (success is never a
// message).
type Severity int

// The severities, least serious first, so that they compare: Error >
// Warning.
const (
	// Informational is a remark: nothing is wrong, but something is worth
	// knowing.
	Informational Severity = iota
	// Warning is something probably wrong that still compiles: the MACRO
	// file is written.
	Warning
	// Error is something wrong: compilation goes on to find more
	// problems, but no MACRO file is written.
	Error
	// Fatal is a problem the compiler can't go past (an %INCLUDE file it
	// can't read, say): it stops at once.
	Fatal
)

// Letter is the severity's letter in a VMS message: I, W, E, or F.
func (s Severity) Letter() string {
	return [...]string{"I", "W", "E", "F"}[s]
}

// Status is the severity as the low three bits of a VMS condition value
// (STS$K_WARNING 0, STS$K_SUCCESS 1, STS$K_ERROR 2, STS$K_INFO 3,
// STS$K_SEVERE 4), for a command that sets $STATUS from its worst
// message.
func (s Severity) Status() uint32 {
	return [...]uint32{3, 0, 2, 4}[s]
}

// String is the severity's name, for tests and dumps.
func (s Severity) String() string {
	return [...]string{"informational", "warning", "error", "fatal"}[s]
}

// Position is where in the source a message is about.
type Position struct {
	// File is the source file's full specification, as the user should
	// see it (a volume file's with its version, or a host path).
	File string

	// Shown is the file as the message names it, if not File (the
	// source file's Shown: a host path in quotes).
	Shown string

	// Line is the line number within File, counted from 1; 0 means the
	// message is about the file as a whole.
	Line int

	// Column is the character within the line, counted from 1; 0 means
	// the whole line, and no pointer is drawn.
	Column int

	// Text is the source line itself, quoted under the message.
	Text string

	// Listing is the line's number in the compilation, every line read
	// counted (source.Line's Listing), which places the message under its
	// line in the listing; 0 if the message's maker didn't know it.
	Listing int
}

// fileName is the file as the message names it: Shown if the file has
// one, otherwise File.
func (p Position) fileName() string {
	if p.Shown != "" {
		return p.Shown
	}

	return p.File
}

// Message is one reported problem.
type Message struct {
	Severity Severity
	Ident    string // the message's identifier: UNDECLARED
	Text     string // its text, with the arguments filled in
	Pos      Position
}

// String is the message as the PLI command prints it: the VMS-style first
// line, then, if the message has a place, where it is, the line, and a
// pointer to its column. The lines are separated by newlines, with no
// newline at the end.
func (m Message) String() string {
	var b strings.Builder

	fmt.Fprintf(&b, "%%PLIG-%s-%s, %s", m.Severity.Letter(), m.Ident, m.Text)

	switch {
	case m.Pos.Line > 0:
		fmt.Fprintf(&b, "\n  at line %d of %s", m.Pos.Line, m.Pos.fileName())
	case m.Pos.File != "":
		fmt.Fprintf(&b, "\n  in %s", m.Pos.fileName())
	}

	if m.Pos.Line > 0 && m.Pos.Text != "" {
		fmt.Fprintf(&b, "\n  %s", m.Pos.Text)

		if m.Pos.Column > 0 {
			fmt.Fprintf(&b, "\n  %s", pointer(m.Pos.Text, m.Pos.Column))
		}
	}

	return b.String()
}

// pointer is the line drawn under a quoted source line to point at a
// column: blanks up to it, then a caret. Where the source line has a tab
// the pointer has one too, so the caret lines up with the column however
// wide the terminal shows a tab. (FORTRAN's messages draw dashes; PL/I
// is free-form, so its lines are often indented, and a caret under blanks
// is easier to read against them.)
func pointer(text string, column int) string {
	var b strings.Builder

	for i := 0; i < column-1; i++ {
		if i < len(text) && text[i] == '\t' {
			b.WriteByte('\t')
		} else {
			b.WriteByte(' ')
		}
	}

	b.WriteByte('^')

	return b.String()
}

// List collects the messages of one compilation, in the order they were
// reported.
type List struct {
	messages []Message

	// Limit is /ERROR_LIMIT: when this many errors and warnings have been
	// reported, ERRLIMIT, a fatal message, is reported and the list
	// records nothing more (Stopped); 0 is no limit. Fatal messages don't
	// count, as each stops the compilation anyway (the 1983 manual's 3.2).
	Limit int

	// stopped is set once the limit is reached.
	stopped bool
}

// Stopped reports whether the error limit was reached: the compilation
// should run no more passes.
func (l *List) Stopped() bool {
	return l.stopped
}

// record adds a message, unless the limit was reached, and stops at the
// limit.
func (l *List) record(m Message) {
	if l.stopped {
		return
	}

	l.messages = append(l.messages, m)

	if l.Limit > 0 && (m.Severity == Error || m.Severity == Warning) &&
		l.Count(Error)+l.Count(Warning) >= l.Limit {
		l.messages = append(l.messages, Make("ERRLIMIT", Position{}, l.Limit))
		l.stopped = true
	}
}

// Report records the message whose identifier is ident (an entry of the
// table in messages.go), about the place pos, with args filling in its
// text's format verbs. An identifier not in the table is a mistake in
// the compiler, not in the program being compiled, so it panics.
func (l *List) Report(ident string, pos Position, args ...any) Message {
	m := Make(ident, pos, args...)
	l.record(m)

	return m
}

// ReportAs is Report for a message whose severity its statement chooses:
// USERDIAG, the user's own message, whose severity is %INFORM's, %WARN's,
// %ERROR's, or %FATAL's (the 1983 manual's 20.2.3.9). The table's severity
// is replaced by s.
func (l *List) ReportAs(s Severity, ident string, pos Position, args ...any) Message {
	m := Make(ident, pos, args...)
	m.Severity = s
	l.record(m)

	return m
}

// Make is the message Report would record, without recording it: for a
// message about the compilation itself, such as its summary, which isn't
// one of the problems counted.
func Make(ident string, pos Position, args ...any) Message {
	kind, ok := messages[ident]
	if !ok {
		panic("diag: no message " + ident)
	}

	return Message{
		Severity: kind.Severity,
		Ident:    ident,
		Text:     fmt.Sprintf(kind.Format, args...),
		Pos:      pos,
	}
}

// Messages returns the messages reported, in order.
func (l *List) Messages() []Message {
	return append([]Message(nil), l.messages...)
}

// Count returns how many messages of severity s were reported.
func (l *List) Count(s Severity) int {
	n := 0

	for _, m := range l.messages {
		if m.Severity == s {
			n++
		}
	}

	return n
}

// Worst returns the most serious severity reported, and false if nothing
// was.
func (l *List) Worst() (Severity, bool) {
	if len(l.messages) == 0 {
		return Informational, false
	}

	worst := Informational

	for _, m := range l.messages {
		worst = max(worst, m.Severity)
	}

	return worst, true
}

// Failed reports whether an error or a fatal error was reported: if so,
// the compilation produces no MACRO file.
func (l *List) Failed() bool {
	worst, reported := l.Worst()

	return reported && worst >= Error
}

// Summary is the message that closes a compilation that reported anything
// (docs/planning/PHASE-119, Decision 19), as the 1983 manual's compiler's
// closing line does:
//
//	%PLIG-I-SUMMARY, Completed with 1 error(s), 0 warning(s), 2 informational message(s)
//
// Errors count fatal messages too. A compilation that reported nothing has
// no summary and says nothing, as MACRO and LINK say nothing when all is
// well; that is govax's choice (the manual shows only compilations with
// messages).
func (l *List) Summary() (Message, bool) {
	if len(l.messages) == 0 {
		return Message{}, false
	}

	return Make("SUMMARY", Position{}, l.Count(Error)+l.Count(Fatal), l.Count(Warning), l.Count(Informational)), true
}

// Article is word with "a" or "an" before it, as a message names a
// keyword: "a DO", "an IF". The choice goes by the word's first letter,
// which is right for PL/I's keywords.
func Article(word string) string {
	if word != "" && strings.ContainsRune("AEIOU", rune(word[0])) {
		return "an " + word
	}

	return "a " + word
}
