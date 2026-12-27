// Package diag holds the diagnostic messages of the FORTRAN compiler: the
// errors, warnings, and informational messages that it reports about a source
// program.
//
// The messages of a compiler are its user interface. A good message states
// what is wrong and where, and shows the line. Every pass of the compiler
// reports through this package, so a message has the same form whichever pass
// found the problem:
//
//	%FORT-E-UNDEFLBL, statement label 20 is never defined
//	  at line 14 of DUA0:[WORK]SQUARES.FOR;1
//	          GO TO 20
//	          ------^
//
// The first line has the form of every VMS message: the facility (FORT, the
// compiler), a severity letter, an identifier, and the text. The second line
// gives the position. The last two lines quote the source line and point at
// the column where the problem starts.
//
// The package is a leaf: it imports nothing else of govax. The passes report
// to it, the FORTRAN command displays the result, and package listing places
// the messages under the lines that they concern.
//
// # Messages and lists
//
// A [List] collects the messages of one compilation. A pass calls
// [List.Report] with the identifier of a message, a [Position], and the
// arguments that the text needs. A pass never writes message text itself.
//
// The severity and the wording of each message are in one table, messages in
// messages.go, which is keyed by the identifier. This keeps the wording
// consistent, and it lets a test examine every message that the compiler can
// report. Report panics if the table has no such identifier, because that is
// a mistake in the compiler.
//
// The severities are ordered, so that they can be compared:
//
//   - [Informational] is a remark about a correct program.
//   - [Warning] is something that is probably wrong. The program still
//     compiles.
//   - [Error] is something that is wrong. The compiler continues, in order to
//     report as many problems as it can, but it produces no output.
//   - [Fatal] is a problem that the compiler cannot pass, such as an INCLUDE
//     file that it cannot read.
//
// [List.Failed] answers the question that matters at the end: whether the
// compiler can write its output.
//
// # Warning classes
//
// The /WARNINGS qualifier selects classes of warnings. warnings.go defines
// [Warnings], the setting, and [Warnings.With], which applies the keywords of
// the qualifier. [Warnings.Held] identifies the messages that a setting
// suppresses, and [List.Drop] removes them at the end of a compilation. A
// pass that detects an optional condition, such as an unused variable, tests
// the setting itself before it does the work.
//
// # Adding a message
//
// To add a message, follow these steps:
//
//   - Add an entry to the messages table, with a short uppercase identifier,
//     a severity, and a format for fmt. The section "Message texts" of
//     docs/planning/STYLE-GUIDE.md has the rules for the wording.
//   - Report it from the pass that finds the problem, at the position of the
//     token that is wrong.
//   - Add a case to the tests of that pass that causes the message.
//
// Two entries have special uses. NOTIMPL reports a statement or a form that
// the compiler recognizes but does not support, so that no program runs with
// a feature silently missing. COMPILERBUG reports a failure of the compiler
// itself, such as generated MACRO-32 that does not assemble.
//
// A mistake is reported once. A pass that continues after an error marks what
// was wrong, so that the uses of it do not produce more messages. The
// documentation of package sema describes how.
//
// # Testing
//
// TestTable checks the identifier and the text of every entry in the table.
// TestReportUnknownPanics checks the panic. The messages themselves are
// tested where they are reported, in the packages of the passes.
package diag
