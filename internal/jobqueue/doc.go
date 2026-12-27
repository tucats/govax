// Package jobqueue implements the queue database, which records the batch and
// print queues, the jobs in them, and the rules for what may happen to each.
//
// On VMS, SUBMIT places a command procedure in a batch queue and PRINT places
// files in a printer queue. A detached process, the queue manager, keeps
// them in a database that outlives a reboot, and starts each job when its
// queue is free. In govax, internal/corevms is the queue manager (queues.go)
// and this package is its database. The queue manager asks this package what
// to do, and then creates the batch process or prints the files.
//
// # Contents
//
// A [Database] is the whole database. It has the state of the manager, the
// queues, the jobs, the forms, and the characteristics.
//
//   - A [Queue] is a batch queue, a printer queue, or a generic queue, which
//     passes its jobs to one of several printer queues. It has limits for its
//     jobs, a protection, and a state such as stopped, idle, busy, or paused.
//     Server and terminal queues are not supported.
//   - A [Job] has an entry number, which is unique across all queues. It also
//     has a user, its files, up to 8 parameters, its options, and a state such
//     as pending, holding, executing, or retained.
//   - A form describes the paper and the page layout (forms.go). The form
//     DEFAULT always exists.
//   - A characteristic is a number from 0 to 127 with a name
//     (characteristics.go). A job that asks for one runs only on a queue that
//     has it.
//
// Job.Local records that a local process submitted the job. The batch process
// of any other job counts as remote, and is refused the host's files when the
// host is locked. See "docs/planning/PHASE-186 - host lockdown.md".
//
// # The file
//
// The database is a JSON file on the host, qman.json in the profile's root
// (~/.govax/default_root/qman.json for the default profile), or the file that
// vax.queue.file names. [Load] checks the whole file and names the line of an
// error. [Database.Save] writes a temporary file and renames it.
//
// Two host locks protect it (internal/hostlock), and they have different
// purposes:
//
//   - [Update] holds a lock while it reads, changes, and writes the file, so
//     that sessions sharing it do not lose each other's changes. Every change
//     must use it.
//   - [LockManager] is held by the one session that runs the queue manager,
//     for as long as it runs. Only that session starts jobs.
//
// The format is version 2. A version 1 file, which has only batch queues, is
// converted when it is read (version1.go).
//
// # Rules
//
// Two tables hold the rules for operations. queueRules (queue.go) and jobRules
// (job.go) have a row for each operation and a column for each state. A
// refused operation returns a [Refusal] that names its JBC$_ condition, as the
// VMS job controller returns it. To change what an operation may do, change
// its row. TestQueueRulesEveryCell and TestJobRules cover the tables.
//
// The other rules are methods of the Database:
//
//   - [Database.NextJob] selects the job that a queue runs next. The order is
//     by priority, then by size on a printer queue, and then by submission.
//   - [Database.PendingReasons] reports why a job waits, such as a form that is
//     not in the printer.
//   - [Database.ReleaseDue] releases the jobs whose /AFTER time has passed, and
//     [Database.NextTime] is the next such time.
//   - [Database.Finish] decides whether a finished job is requeued, retained,
//     or deleted.
//   - [Database.Recover] prepares the database when a session starts the
//     manager. A job that was executing is requeued if it was submitted with
//     /RESTART. Otherwise it ends with JBC$_QUERESET. With
//     vax.queue.autostart, which is the default, each queue returns to the
//     started or paused state that it had. Without it every queue is stopped.
//
// # Limits of the package
//
// This package knows nothing of processes, DCL, RMS, or the VAX. Times are Go
// times, and a job's result is a condition value. It does not check access to
// a queue. internal/corevms does that with the rule of internal/security
// before it calls an operation here.
//
// # Testing
//
// The unit tests follow the behavior recorded on VMS 7.1 by the probes
// testdata/bat98 and testdata/prt161. See also
// "docs/planning/PHASE-98 - batch queues.md" and
// "docs/planning/PHASE-161 - print queues.md".
package jobqueue
