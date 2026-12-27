// Package lck implements the rules of the VMS lock manager, which lets processes
// take turns with the things that they share.
//
// The package is plain Go with no dependency on the CPU or on VMS, so the rules
// can be tested alone. It is reached in two ways. internal/corevms carries out
// the $ENQ, $DEQ, and $GETLKI system services with it, and internal/rms uses it
// directly for its file and record locks.
//
// # Background
//
// Processes that share a file, a section of memory, or a record need an orderly
// way to use it. VMS provides one mechanism for all of these. A process asks
// for a lock on a resource. A resource is only a name of 1 to 31 bytes, on which
// the cooperating processes agree. The lock manager does not know what the name
// stands for, and nothing prevents a process from using the thing without a
// lock.
//
// A request has a mode, which states how much sharing the process accepts. The
// following table lists the modes and shows which ones two processes can hold at
// the same time:
//
//	                          NL  CR  CW  PR  PW  EX
//	NL  null (a placeholder)  yes yes yes yes yes yes
//	CR  concurrent read       yes yes yes yes yes  -
//	CW  concurrent write      yes yes yes  -   -   -
//	PR  protected read        yes yes  -  yes  -   -
//	PW  protected write       yes yes  -   -   -   -
//	EX  exclusive             yes  -   -   -   -   -
//
// For example, several processes that hold PR can read together. A process that
// asks for EX waits until they have all finished.
//
// # The rules
//
// The rules come from the VMS System Services Reference Manual ($ENQ and $DEQ)
// and from *VAX/VMS Internals and Data Structures* (Kenah and Bate), chapter 13:
//
//   - Each resource has three queues of locks: granted, conversion (granted
//     locks that wait to change their mode, and that keep the old mode until
//     then), and waiting (new locks). The conversion and waiting queues are
//     first in, first out (section 13.1.2).
//   - A new lock is granted at once if its mode is compatible with every
//     granted and converting lock and if nothing is queued before it.
//     Otherwise it waits, or is refused if the request specified NOQUEUE.
//   - A conversion is granted at once if the new mode is no more restrictive
//     than the old one. It is also granted if the new mode is compatible with
//     every other lock on the resource and the conversion queue is empty. A
//     lock never blocks its own conversion (section 13.2.2).
//   - When a lock is released or its mode drops, the conversion queue is
//     granted from its head as far as possible. If it becomes empty, the
//     waiting queue follows in the same way (section 13.2.3).
//   - A lock can have a parent lock that the same process holds. Its resource
//     is then named within the resource of the parent, so the same name under
//     two parents is two resources. RMS places record locks under a file lock
//     in this way. A lock cannot be released while it has sublocks.
//   - A resource name is separate for each UIC group and each access mode. A
//     system lock uses group 0.
//   - Each resource has a value block of 16 bytes, in which cooperating
//     processes can pass information. A lock that is granted or converted
//     upward receives a copy. A PW or EX lock that is released or converted
//     downward stores one. The block becomes invalid when a holder of PW or EX
//     requests it, or when that process ends abnormally.
//   - A lock can ask to be told when it blocks another request. The notice is a
//     blocking AST in VMS terms. A lock is told once for each time that it is
//     granted.
//
// # The Manager and its events
//
// [Manager] is the database of every [Resource] and [Lock]. Its operations are
// Enqueue, Convert, Dequeue, DequeueAll, and Release, which removes every lock of
// a process that ends.
//
// One operation can affect the locks of other processes. For example, releasing
// a lock can grant several waiting ones. The Manager does not notify anyone.
// Each operation returns a list of [Event] values, and the caller must pass the
// list to [Deliver] in the same order. Deliver calls the [Notifier] in the Data
// field of each lock. For a lock of $ENQ, the notifier writes the status block,
// sets the event flag, and queues the AST. For a lock of RMS, it wakes the
// waiting stream. An event that is dropped leaves a process waiting forever.
//
// # Deadlocks
//
// A deadlock is a circle of processes in which each waits for a lock that the
// next one holds. A search for one is expensive, so a request must first wait
// for the time in DeadlockWait, 10 seconds by default. CheckDeadlocks then
// follows the locks that block the request (deadlock.go). If it finds a circle,
// it refuses the request that started the search, and the owner receives
// EventDeadlock. The caller must supply the clock in the Now field and call
// CheckDeadlocks as time passes. NextDeadlockCheck returns the time of the next
// search, so an idle system does not sleep past it.
//
// # Limits of the package
//
// Distribution of locks across a VAXcluster is not supported. The ENQLM quota,
// which limits the number of locks, is enforced by internal/corevms
// (lockquota.go), which also refuses a lock of a more privileged access mode
// than that of the caller. An [Owner] is an opaque process ID, and the Manager
// refuses an operation on the lock of another owner. A Manager has no Go locks,
// because one goroutine runs every process.
//
// # Files, testing, and further reading
//
// The files are manager.go (the operations), mode.go (the modes), deadlock.go
// (the search), and info.go (the questions that $GETLKI asks). The unit tests
// cover each rule. Section 7.9 of docs/VAX-VMS-INTERNALS.md describes how
// processes use locks. The design is in docs/planning/PHASE-47 - RMS and
// processes.md, and deadlock detection in docs/planning/PHASE-49 - record
// updates and locks.md.
package lck
