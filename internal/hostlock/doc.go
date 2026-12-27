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
// other, and the volume would soon be damaged. The same is true of a tape
// image. So internal/rms takes the lock on every container that is put in a
// drive, and holds it until the container is taken out: an exclusive lock
// when the drive can write, a shared one when it cannot. A session that is
// refused the lock is refused the container. The system volume is the one
// exception. A session that finds its container locked reads it without a
// lock, because it cannot run without the volume.
//
// # The ways to take a lock
//
// The caller chooses according to what it should do when the file is in use:
//
//   - [TryLock] returns [ErrLocked] at once. It is for a file that a session
//     keeps for as long as it runs, such as the lock that makes one session
//     the queue manager (internal/jobqueue).
//   - [TryLockFile] does the same for a file that the caller already has open
//     and goes on using, and it can take either kind of lock ([Mode]). Many
//     readers can hold a [Shared] lock together. An [Exclusive] lock, a
//     writer's, allows no other lock beside it.
//   - [Wait] creates the file if necessary and waits for the lock. It is for
//     a short change that many sessions may make, such as an update of the
//     authorization file (internal/uaf), the queue file (internal/jobqueue),
//     or the root directory of a profile (cmd/govax).
//
// Each returns a [Lock], and [Lock.Close] releases it.
//
// # Who holds a lock
//
// The host does not say which process holds a lock. Each process therefore
// writes a small record of every lock it takes, in a directory that all the
// govax processes of one user share, and deletes the record with the lock
// (holders.go). When a lock is refused, [Holders] reads the records so that
// the operator can be told which process has the file. The records are only
// for that message. They never decide whether a file is in use. [SetProcess]
// says where the records go and what they say, and without it there are none.
//
// A [Wait] that lasts 5 seconds is reported to the function that [OnLongWait]
// was given, because the session does nothing else while it waits.
//
// # Rules of the lock
//
// The lock stops only the programs that ask for it. It does not prevent
// another program from reading or writing the file.
//
// The lock belongs to the open file through which it was taken. It ends when
// the Lock is closed or when the process ends for any reason, so a session
// that crashes leaves no lock behind. Two Locks on one file conflict even
// within one process, which lets a test act as two sessions.
//
// Close unlocks the file explicitly before it closes the file. A child process
// that is being started holds a copy of every open descriptor for a moment,
// and closing alone would leave the lock held through that copy.
// TestCloseWithCopy and TestCloseWhileForking check this case.
//
// Some network file systems have no locks. The error of a lock there is one
// that [Unsupported] reports, and the caller decides whether to go on without.
//
// # Host systems
//
// On macOS, Linux, and the BSDs, the lock is flock(2) (lock_unix.go). On
// Windows it is LockFileEx (lock_windows.go). A lock there prevents every
// other open file from reading or writing the bytes it covers, so the lock is
// on one byte far past the end of any container. On any other system the
// functions succeed and lock nothing (lock_other.go).
//
// For the design, see Decision 7 in docs/planning/PHASE-87 - system volume.md,
// and docs/planning/PHASE-207 - container locking.md.
package hostlock
