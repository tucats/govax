// Package hostlock locks a host file against other govax sessions. Two govax
// programs that run at the same time under one user can share host files, and
// this package lets one of them exclude the other.
//
// # The need for a lock
//
// The most important of these files is the container of the system volume. A
// container is a host file that holds the blocks of a VMS disk. A session that
// mounts it keeps a picture of the volume in memory (the allocation bitmap,
// file headers, and directories) and writes that picture back as it runs. If
// two sessions wrote to one container, each would overwrite the changes of the
// other, and the volume would soon be damaged. A session therefore takes the
// lock before it mounts the system volume for writing. A second session finds
// the lock taken and mounts the volume read-only instead.
//
// Only the container of the system volume is locked. Nothing locks the other
// containers that a user attaches or mounts, so nothing stops two sessions
// from writing to one of them.
//
// # The two ways to take a lock
//
// The caller chooses according to what it should do when the file is in use:
//
//   - [TryLock] returns [ErrLocked] at once. It is for a file that a session
//     keeps for as long as it runs: the system container
//     (internal/dclcmd/sysvolume.go), and the lock that makes one session the
//     queue manager (internal/jobqueue).
//   - [Wait] creates the file if necessary and waits for the lock. It is for
//     a short change that many sessions may make, such as an update of the
//     authorization file (internal/uaf), the queue file (internal/jobqueue),
//     or the root directory of a profile (cmd/govax).
//
// Both return a [Lock], and [Lock.Close] releases it.
//
// # Rules of the lock
//
// The lock is advisory. It stops only the programs that ask for it, and it
// does not prevent another program from reading or writing the file.
//
// The lock belongs to the open file through which it was taken. It ends when
// the Lock is closed or when the process ends for any reason, so a session
// that crashes leaves no lock behind. Two Locks on one file conflict even
// within one process, which lets a test act as two sessions.
//
// Close unlocks the file explicitly before it closes the file. A child process
// that is being started holds a copy of every open descriptor for a moment,
// and closing alone would leave the lock held through that copy.
// TestCloseWithCopy checks this case.
//
// # Host systems
//
// On macOS, Linux, and the BSDs, the lock is flock(2) (lock_unix.go). On any
// other system, Windows included, the functions succeed and lock nothing
// (lock_other.go). A lock on Windows is not yet supported.
//
// For the design, see Decision 7 in docs/planning/PHASE-87 - system volume.md.
package hostlock
