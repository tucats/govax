// Package hostprint is the host's side of govax's line printers
// (docs/planning/PHASE-161 - print queues.md, Decisions 4, 5, 6, and 15):
// where a file to print is put, what it is called, and the host command
// that prints it.
//
// A VAX line printer, LPA0: to LPA7:, prints on the host. When a file is
// printed, the queue manager's symbiont writes what VMS would have sent
// the printer into a host file in the printer's queue directory, then
// runs the printer's host command on it, through the host's shell. When
// the command succeeds the host file is deleted; when it fails the file
// stays, for the operator to print again or look at.
//
// # Configuration
//
// Each printer has three settings, each a configuration key:
//
//	vax.printer.lpaN.queue    the queue directory
//	vax.printer.lpaN.command  the host command, with %FILE% for the file
//	vax.printer.lpaN.banner   the flag pages' banner line
//
// and each falls back to the same key of vax.printer.default, so that one
// set of keys configures every printer alike and a printer's own keys
// fine-tune it. A setting that neither key gives is the platform's
// default: the directory govax-PROFILE-lpaN-queue in the host's
// temporary directory, named for the profile (Place) so that two
// profiles' printers never share one, the command "lp %FILE%" (on Windows, a PowerShell pipeline
// to Out-Printer), and the banner the symbiont makes itself. The keys are
// read each time a file is printed (Resolve), so a change takes effect
// with the next file.
//
// LPA0: always exists; LPA1: to LPA7: exist when one of their own keys is
// set (Configured). The default keys make no printer exist.
//
// # The command
//
// The command runs through the host's shell (/bin/sh -c, or PowerShell on
// Windows), in the queue directory, with no standard input. %FILE%, in
// any case, becomes the host file's full path, quoted for the shell
// (CommandFor); a command without %FILE% gets the quoted path as its last
// word. Every part of the host file's name is govax's own (HostFileName):
// the queue's or device's name and the VMS file's name and type, which
// hold only letters, digits, "_", and "-", so nothing a VMS user types
// reaches the shell but those.
//
// A Runner runs the command. ShellRunner runs it on the host; Recorder,
// for tests, records each command and succeeds or fails as told, so no
// test prints anything.
//
// The package is a leaf: it knows nothing of the VAX or VMS, and reads
// the configuration through a function its caller gives it (Settings).
package hostprint
