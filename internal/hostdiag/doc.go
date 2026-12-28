// Package hostdiag tells the person who runs govax on the host what a user of
// the emulated system should not be told, or could not use: which host file is
// locked, and which host process holds it; and what failed inside govax when it
// had to end a user's program.
//
// # Two audiences
//
// When a lock on the host makes govax refuse something, two people may want to
// know. The user who typed the command, who may be connected over the network,
// sees a message of the kind that VMS gives. That message never holds a
// process ID, a profile name, or a host path that the user did not type. The
// person at the host needs exactly those facts to put the problem right, and
// this package gives them to that person alone.
//
// # Where a report goes
//
// A [Reporter] makes the lines of each report and writes them to the host log
// ([Log]), a file in the root directory of the profile. It returns the lines
// for the console, and internal/corevms shows them there
// (System.ReportHostLock in hostreport.go). Reports are not OPCOM messages, so
// they reach no other terminal and never the operator log on the system
// volume, which users with privilege can read.
//
// A user can repeat a refused command as often as they like. The Reporter
// therefore reports each file once, until the holder of the lock changes or
// the lock is obtained, or five minutes have passed, and only counts the
// repeats.
//
// # A process's failure
//
// The same two audiences meet when govax itself fails while it carries out
// something for a user's program, and ends the program's image for it
// ([Reporter.ProcessFailed]). The user sees the VMS message for SS$_BUGCHECK.
// The person at the host is told which process, where, and the text of the
// error, which names the internals of govax. One kind of failure of one user is
// reported once in five minutes and counted after that, so a program that
// fails in a loop cannot fill the console. For the design, see
// docs/planning/PHASE-209 - a process's failure.md, Decision 4.
//
// # The log
//
// Several sessions can share a profile and so a log. Each report is appended
// in one write, with the time and the process ID on every line, so the lines
// of two sessions do not mix. A log that has passed 1 MB when it is next
// written is renamed with ".old" added, and a new one is begun.
//
// With the command-line option --log host, every lock taken and released is
// logged as well ([Reporter.Detail]). With --log-file, the lines also go to
// that file, through the logging of github.com/tucats/gopackages.
//
// For the design, see docs/planning/PHASE-207 - container locking.md,
// Decisions 11 to 17.
package hostdiag
