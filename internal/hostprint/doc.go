// Package hostprint prints files on the host. It is the host side of the line
// printers that govax emulates, LPA0: to LPA7:.
//
// When a VMS user prints a file, internal/symbiont produces the bytes that a
// VAX would have sent to the printer, as a text file. The queue manager in
// internal/corevms (printjobs.go) then uses this package to choose a name and
// a directory for the text file, and to run the host command that prints it:
//
//	PRINT -> queue manager -> symbiont -> host file -> host command
//	         (corevms)                    (this package)
//
// If the command succeeds, the host file is deleted. If it fails, the file
// stays, so that the operator can examine it or print it again.
//
// The package knows nothing of the VAX or VMS. It imports only
// internal/hostpath, and reads the configuration through a function that its
// caller supplies ([Settings]).
//
// # Configuration
//
// Each printer has three settings (config.go):
//
//	vax.printer.lpaN.queue    the directory for its files
//	vax.printer.lpaN.command  the host command, with %FILE% for the file
//	vax.printer.lpaN.banner   the banner line on its flag pages
//
// If a key is not set, the same key of vax.printer.default applies, for
// example vax.printer.default.command. If that is not set either, the platform
// decides:
//
//   - The directory is govax-PROFILE-lpaN-queue in the temporary directory of
//     the host. The name of the profile keeps the files of two systems apart.
//   - The command is "lp %FILE%", or a PowerShell pipeline to Out-Printer on
//     Windows.
//   - The banner is the one that the symbiont composes.
//
// A relative directory starts at the root directory of the profile ([Place]).
// [Resolve] reads the keys each time a file is printed, so a change takes
// effect with the next file.
//
// LPA0: always exists. LPA1: to LPA7: exist only if one of their own keys is
// set ([Configured]). The default keys do not create a printer.
//
// # Safety of the command
//
// The command runs through the shell of the host, so a file name from a VMS
// user must never be able to add a command. Two rules ensure this, and both
// must hold:
//
//   - A host file name has only letters, digits, "_", "-", and one "." before
//     the type. [HostFileName] replaces every other character (names.go).
//   - [Printer.CommandFor] puts the full path into the command with the quoting
//     that the shell needs at that point (command.go). %FILE% can be in upper
//     or lower case. A command without %FILE% has the path added at the end.
//
// # Running the command
//
// A [Runner] runs the command (run.go). [ShellRunner] runs it with /bin/sh, or
// PowerShell on Windows, in the queue directory and with no input. If the job
// is canceled, it stops the command and, on Unix, every process that the
// command started. [Recorder] is the Runner for tests. It records the commands
// and prints nothing. A test must never use ShellRunner with the default
// command, because that would print on a real printer.
//
// # Testing
//
// TestResolve and TestCommandFor cover the configuration and the quoting. The
// design is in docs/planning/PHASE-161 - print queues.md.
package hostprint
