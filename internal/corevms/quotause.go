package corevms

import (
	"github.com/tucats/govax/internal/rms"
)

// What a process has used of its quotas (docs/planning/PHASE-212 -
// process quotas.md).
//
// A VMS quota has a limit and an active count. The count starts at the
// limit and goes down as the process uses the resource; at 0 nothing is
// left (VAX/VMS Internals and Data Structures, table 20-3). ASTLM, BIOLM,
// and DIOLM are the process's own (the PCB's PCB$W_ASTCNT, BIOCNT, and
// DIOCNT). BYTLM, FILLM, TQELM, ENQLM, PGFLQUOTA, and PRCLM are the job's
// (the JIB's), shared by every process of the job.
//
// VMS keeps each count in a field that a service decrements when it takes
// the resource and that something else increments when the resource is
// given back: an AST's delivery, an I/O request's completion, a file's
// close. govax keeps no such field. A count here is derived: the limit
// less what is outstanding now, counted from the objects that hold the
// resource (the AST queue, the timer queue, the pending I/O requests, the
// open file table). A request can end many ways (completion, $CANCEL,
// $DASSGN, image rundown, the process's deletion, a failure), and a
// counter needs its increment on every one of them. A derived count has
// none to forget: when the object goes, its charge goes.
//
// This file has one function per quota for what is outstanding, and one
// for what is left. $GETJPI's count items (getjpi.go) and the services'
// checks call them, so a count and its check can't disagree.
//
// The paging file quota and the subprocess limit keep the counters they
// had (pgflquota.go, job.go), and the enqueue limit its own derived count
// (lockquota.go).

// aloneInJob reports whether env's process is the only one of its job: a
// job with no subprocess. The pooled counts of such a job are the
// process's own, which is the common case and the cheap one: a job's
// byte limit is asked about at each terminal transfer (chargeBytes).
func (env *Environment) aloneInJob() bool {
	return env.System == nil || env.Process.Job.SubprocessCount == 0
}

// jobMembers returns the processes of env's job, env among them.
func (env *Environment) jobMembers() []*Environment {
	if env.System == nil {
		return []*Environment{env}
	}

	job := env.Process.Job

	var members []*Environment

	for _, p := range env.Processes() {
		if p.Process != nil && p.Process.Job == job {
			members = append(members, p)
		}
	}

	if len(members) == 0 {
		// A process that the table doesn't hold (a test's): itself.
		members = append(members, env)
	}

	return members
}

// left is a limit less what is used of it, never below 0.
func left(limit, used uint32) uint32 {
	return limit - min(used, limit)
}

// The AST limit (ASTLM).
//
// VMS charges an AST from the moment it is asked for until it is
// delivered. $DCLAST charges at once. A service that takes an astadr
// argument ($QIO, $SETIMR, $ENQ, ...) charges when the request is made,
// and the request's own control block becomes the AST's when the request
// completes. An AST that the system queues for its own reasons (the
// command interpreter's Ctrl/Y AST, $FORCEX's exit) isn't charged: the
// AST control block's ACB$V_QUOTA flag says which kind one is (section
// 7.2 of the book), and astRequest's charged field is that flag.

// outstandingASTs is how many ASTs the process has asked for that are
// still to be delivered:
//
//   - the queued ASTs that were charged;
//   - the $SETIMR timers that queue one when they expire;
//   - the lock requests whose completion AST is still to come;
//   - the pending $QIO requests that queue one when they complete;
//   - the Ctrl/C and Ctrl/Y ASTs enabled on a terminal channel, and the
//     attention ASTs enabled on a mailbox channel, each charged until
//     it is delivered or cancelled (section 7.5);
//   - the wakeups that the process scheduled, for itself or for another
//     process, each charged until it happens or is cancelled (section
//     11.4.2);
//   - what the process's command interpreter holds (quotastanding.go).
func (env *Environment) outstandingASTs() uint32 {
	n := env.cliCharge().asts

	for _, a := range env.Process.ast.queue {
		if a.charged {
			n++
		}
	}

	for _, t := range env.timers {
		if !t.wake && t.astadr != 0 {
			n++
		}
	}

	for _, r := range env.pendingIO {
		if !r.done && r.astadr != 0 {
			n++
		}
	}

	n += env.pendingLockASTs()
	n += uint32(len(env.attentionASTs))
	n += env.mailboxAttentionASTs()
	n += env.scheduledWakeups()

	return n
}

// mailboxAttentionASTs is how many attention ASTs the process has
// enabled on its mailbox channels (IO$_SETMODE with IO$M_READATTN,
// IO$M_WRTATTN, or IO$M_MB_ROOM_NOTIFY) that are still to be delivered.
func (env *Environment) mailboxAttentionASTs() uint32 {
	if env.Mailboxes == nil {
		return 0
	}

	n := uint32(0)

	for _, c := range env.channels {
		if c == nil || c.Device == nil {
			continue
		}

		m, ok := env.Mailboxes.For(c.Device)
		if !ok {
			continue
		}

		for _, list := range [][]attentionRequest{m.readAttention, m.writeAttention, m.roomAttention} {
			for _, a := range list {
				if a.channel == c {
					n++
				}
			}
		}
	}

	return n
}

// scheduledWakeups is how many wakeups ($SCHDWK) the process has asked
// for that are still in a timer queue, its own or another process's.
func (env *Environment) scheduledWakeups() uint32 {
	targets := []*Environment{env}
	if env.System != nil {
		targets = env.Processes()
	}

	n := uint32(0)

	for _, p := range targets {
		for _, t := range p.timers {
			if t.wake && t.requester == env {
				n++
			}
		}
	}

	return n
}

// remainingASTs is JPI$_ASTCNT: what is left of the AST limit.
func (env *Environment) remainingASTs() uint32 {
	return left(env.Process.ASTLimit, env.outstandingASTs())
}

// The I/O limits (BIOLM and DIOLM).
//
// Each limits how many I/O requests of its kind the process may have
// outstanding at once: buffered (a terminal's, a mailbox's) or direct (a
// disk's, a tape's). VMS charges a request when $QIO queues it and gives
// the charge back at I/O completion (section 18.3.3). Most of govax's
// requests complete inside the $QIO call, so only one that pends holds a
// charge: a read of a terminal or of an empty mailbox, a tape's wait.

// outstandingIO is how many of the process's $QIO requests are pending,
// buffered and direct. A request that RMS makes for a record (noFlag) is
// RMS's, which VMS's RMS charges as its own $QIO; it counts too.
func (env *Environment) outstandingIO() (buffered, direct uint32) {
	for _, r := range env.pendingIO {
		if r.done || r.channel == nil {
			continue
		}

		if isDirectIO(r.channel.Device) {
			direct++
		} else {
			buffered++
		}
	}

	return buffered, direct
}

// remainingBufferedIO is JPI$_BIOCNT, and remainingDirectIO JPI$_DIOCNT:
// what is left of BIOLM and of DIOLM.
func (env *Environment) remainingBufferedIO() uint32 {
	buffered, _ := env.outstandingIO()

	return left(env.Process.BufferedIOLimit, buffered)
}

func (env *Environment) remainingDirectIO() uint32 {
	_, direct := env.outstandingIO()

	return left(env.Process.DirectIOLimit, direct)
}

// The timer queue entry limit (TQELM), a job's.
//
// $SETIMR charges one entry for each timer request, given back when the
// timer expires or $CANTIM cancels it (section 11.4.1). A scheduled
// wakeup ($SCHDWK) is an entry of the same queue. The book says that it
// is charged to the AST limit (section 11.4.2) and the System Services
// manual that it uses TQELM; VMS 7.1 charged both, to the process that
// asked for the wakeup and to its job (testdata/quo212, the cases TM and
// LW). A temporary common event flag cluster takes an entry from the
// job that created it until its last association goes ($ASCEFC's
// description; the same probe's EF).

// outstandingTimers is how many timer queue entries env's job holds:
// the timer requests of its processes, the wakeups that its processes
// asked for (in whichever process's queue they wait), the temporary
// common event flag clusters that it created, a WAIT command that one of
// its processes is in, and what its processes' command interpreters
// hold (quotastanding.go).
func (env *Environment) outstandingTimers() uint32 {
	job := env.Process.Job
	n := uint32(0)

	everyone := []*Environment{env}
	if env.System != nil {
		everyone = env.Processes()
	}

	for _, p := range everyone {
		if p.Process == nil {
			continue
		}

		if p.Process.Job == job {
			n += p.cliCharge().timers

			// DCL's WAIT is a timer request on VMS: its creator saw a
			// subprocess's WAIT as one entry fewer (testdata/quo212's
			// D6). govax's is a wait for the host's time (WaitUntil).
			if w := p.waiting; w != nil && w.timer {
				n++
			}
		}

		for _, t := range p.timers {
			switch {
			case t.wake:
				if t.requester != nil && t.requester.Process.Job == job {
					n++
				}
			case p.Process.Job == job:
				n++
			}
		}
	}

	if env.EventFlagClusters != nil {
		for _, c := range env.EventFlagClusters.clusters {
			if !c.Permanent && c.creator == job {
				n++
			}
		}
	}

	return n
}

// remainingTimers is JPI$_TQCNT: what is left of the job's TQELM.
func (env *Environment) remainingTimers() uint32 {
	return left(env.Process.Job.Pooled.TQELM, env.outstandingTimers())
}

// The open file limit (FILLM), a job's.
//
// VMS charges one for each file a process of the job has open, when the
// file system's access function opens it, and gives it back at the
// close. A file here is:
//
//   - an entry of a process's RMS file table that is a file on a volume
//     or a tape: the files that an image opened, and the
//     process-permanent files that outlive it (DCL's OPEN, a log that
//     SYS$OUTPUT is, a batch job's input);
//   - DCL's entry for the command procedures that it runs, one file
//     however deep they call each other, as VMS 7.1 counted them
//     (testdata/quo212, the case D3);
//   - the file of the image that a process runs, unless it is a known
//     image (StartImage);
//   - a file that a program accesses on a channel itself, on a disk or a
//     tape (IO$_ACCESS, IO$_CREATE, or RMS's user file open).
//
// The terminal, a mailbox, and the null device aren't files. A file that
// a subprocess borrows from its creator (its /OUTPUT) is one file,
// counted once. A file that a utility written in Go opens while it runs
// isn't in any table, and isn't counted.

// outstandingFiles is how many files the processes of env's job have
// open.
func (env *Environment) outstandingFiles() uint32 {
	if env.aloneInJob() {
		return env.ownFiles()
	}

	seen := map[*rms.FileHandle]bool{}
	n := uint32(0)

	for _, p := range env.jobMembers() {
		if p.Process.imageFile {
			n++
		}

		n += p.channelFiles()

		if p.files == nil {
			continue
		}

		for _, h := range p.files.OpenFiles() {
			seen[h] = true
		}
	}

	return n + uint32(len(seen))
}

// channelFiles is how many of the process's channels have a file
// accessed on them.
func (env *Environment) channelFiles() uint32 {
	n := uint32(0)

	for _, c := range env.channels {
		if c != nil && (c.acp != nil || c.tape != nil) {
			n++
		}
	}

	return n
}

// ownFiles is how many files the process itself has open: its table's,
// its channels', and its image's.
func (env *Environment) ownFiles() uint32 {
	n := env.channelFiles()

	if env.Process.imageFile {
		n++
	}

	if env.files != nil {
		n += uint32(env.files.CountOpenFiles())
	}

	return n
}

// remainingFiles is JPI$_FILCNT: what is left of the job's FILLM.
func (env *Environment) remainingFiles() uint32 {
	return left(env.Process.Job.Pooled.FILLM, env.outstandingFiles())
}

// The buffered I/O byte limit (BYTLM), a job's.
//
// VMS charges it for the system buffers that the job's buffered I/O
// requests hold while they are outstanding, and for two things that
// last: a temporary mailbox (its buffer quota and its control block,
// until the mailbox is deleted; section 18.5.1) and an open file (its
// window control block, until the close). Those two are taken from the
// count and from the limit itself, so JPI$_BYTLM can be below the
// account's BYTLM, and JPI$_BYTCNT below that. VMS 7.1's counts gave
// the sizes (quotacharge.go's mailboxCharge and openFileBytes).

// byteLimit is JPI$_BYTLM: the job's BYTLM less what is taken from the
// limit itself.
func (env *Environment) byteLimit() uint32 {
	return left(env.Process.Job.Pooled.BYTLM, env.bytesOffLimit())
}

// bytesOffLimit is what is taken from the job's byte limit itself: the
// temporary mailboxes that the job created, whichever process holds a
// channel to one now, the job's open files, and what its processes'
// command interpreters hold (quotastanding.go).
func (env *Environment) bytesOffLimit() uint32 {
	n := openFileBytes*env.outstandingFiles() + env.jobCLIBytes()

	if env.Mailboxes != nil {
		job := env.Process.Job

		for _, m := range env.Mailboxes.byDevice {
			if m.creator == job {
				n += m.charge
			}
		}
	}

	return n
}

// outstandingBytes is how many bytes the job's pending buffered I/O
// requests hold: its processes' pending terminal reads (chargeIO).
func (env *Environment) outstandingBytes() uint32 {
	if env.aloneInJob() {
		return env.pendingBytes()
	}

	n := uint32(0)

	for _, p := range env.jobMembers() {
		n += p.pendingBytes()
	}

	return n
}

// pendingBytes is what the process's own pending requests hold of the
// job's byte limit.
func (env *Environment) pendingBytes() uint32 {
	n := uint32(0)

	for _, r := range env.pendingIO {
		if !r.done {
			n += r.bytes
		}
	}

	return n
}

// remainingBytes is JPI$_BYTCNT: what is left of the job's byte limit.
func (env *Environment) remainingBytes() uint32 {
	return left(env.byteLimit(), env.outstandingBytes())
}
