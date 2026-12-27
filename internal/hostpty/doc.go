// Package hostpty runs a host program on a pseudo-terminal of the host. The
// package is a leaf: it knows nothing of govax or of VMS.
//
// # Pseudo-terminals
//
// A program such as a text editor expects to run at a terminal, which has a
// size, input modes, and signals (Ctrl/C sends SIGINT). A pseudo-terminal
// lets another program take the place of the person at that terminal. It is a
// pair of files that the kernel of the host connects:
//
//	govax <--> master | kernel | slave <--> host program
//
// The host program is started with the slave as its controlling terminal, and
// to the program it is a real terminal. The holder of the master reads
// what the program writes, and writes the keys that the program reads.
//
// Two packages use this one:
//
//   - internal/sshline runs the host editor for a user who is logged in over
//     SSH and uses EDIT. The keys of the user are written to the master, and
//     what the editor displays is sent back to the user.
//   - internal/termscript runs a program such as the SIMH VAX simulator, so
//     that a terminal script can type at it.
//
// # Organization
//
// [Start] starts a program on a new pseudo-terminal of a given size and
// returns a [PTY]. The program leads a session and a process group of its
// own, so that [PTY.HangUp] also reaches the programs that it starts. A
// hang-up sends SIGHUP, and then SIGKILL if the program does not end in time.
// [Open] only opens a pair.
//
// The implementation uses the ioctl calls of the kernel directly and needs no
// cgo. pty_darwin.go and pty_linux.go open a pair, because the two systems
// name the slave differently. pty_unix.go holds what they share. On every
// other host, Windows included, pty_other.go sets [Supported] to false, and
// Start and Open return [ErrUnsupported]. A caller should test Supported
// before it offers the feature.
//
// # Maintenance rules
//
//   - Set the first size at the slave. macOS refuses to set it at a master
//     whose slave is not open.
//   - Close the copy of the slave in govax after the program has started.
//     Otherwise the master never reports the end of the output.
//   - Use the control function to reach the descriptor of a file, not the Fd
//     method. Fd makes the file blocking, and closing it would then not end
//     a Read that is waiting.
//
// The tests run real programs, including vi. The design is Decision 10 of
// docs/planning/PHASE-147 - SSH.md.
package hostpty
