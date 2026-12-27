// Package diag holds the messages of the PL/I compiler: the errors, warnings,
// and remarks that it reports about a program.
//
// Every pass reports through a [List], which the driver (internal/pli)
// creates for each compilation. The driver asks the List whether to continue,
// and the PLI command and the listing print the messages. The package knows
// nothing of the other passes. It has its own type for a place in the source,
// [Position], so that no import cycle can occur.
//
// # Form of a message
//
// A good message states what is wrong and shows where:
//
//	%PLIG-E-UNDECLCALL, COUNTR is never declared: an entry must be declared ENTRY to be called (13.2)
//	  at line 14 of DUA1:[WORK]METRIC.PLI;1
//	        CALL COUNTR(X);
//	             ^
//
// The first line has the standard form of a VMS message. PLIG is the facility,
// the name of the program that reports the message, and VAX-11 PL/I used the
// same name. E is the severity, and UNDECLCALL is the identifier, which a user
// can look up. The other lines quote the source and point to the column.
//
// The severities ([Severity]) are:
//
//   - I, informational: a remark.
//   - W, warning: the program is compiled, but it is perhaps not what the
//     programmer intended.
//   - E, error: no output is written, but the compilation continues, to find
//     more errors.
//   - F, fatal: the compilation stops.
//
// # Message table
//
// The table messages in messages.go has an entry for each identifier, with the
// severity and the text. A pass names the identifier and supplies the
// arguments:
//
//	messages.Report("DUPLABEL", pos.Diag(), name, line)
//
// No pass writes message text of its own. This keeps the wording consistent,
// and it lets a test examine every message. Report panics if the identifier is
// not in the table. The exception is [List.ReportAs], which reports USERDIAG
// with the severity that a %WARN or %ERROR statement in the program asks for.
//
// # Result of a compilation
//
// The List counts what it receives. [List.Failed] is true after an error or a
// fatal message, and the compiler then writes no output. [List.Limit]
// implements /ERROR_LIMIT: at the limit, the List adds the message ERRLIMIT
// and ignores the rest. [List.Summary] is the last line of the output, with
// the counts.
//
// The function [FindKeyword] is also here. It matches the keywords of
// qualifiers, which a user can abbreviate.
//
// # New messages
//
//  1. Add an entry to the table. Follow the section "Message texts" of
//     docs/planning/STYLE-GUIDE.md. TestTable checks the form of the
//     identifier and the text.
//  2. Report it from the pass.
//  3. Add an example to the program of errors in the testdata directory of
//     that pass, so that a golden file shows it.
//
// The numbers in some texts, such as (13.2), are sections of the 1983 manual,
// Programming in VAX-11 PL/I.
package diag
