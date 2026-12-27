package corevms

import (
	"bufio"
	"slices"
	"time"

	"github.com/tucats/govax/internal/sched"
)

// The shared terminal (docs/planning/PHASE-46 - interprocess comm.md, subtask
// 7): a process reading the terminal waits in the scheduler, not in a host
// read, so the other processes run while it waits for someone to type.
//
// # How a read waits
//
// Every process reading a terminal reads it through the same buffer
// (Terminal.reader), so nothing one process's read takes ahead is lost to
// another's. A read (a terminal $QIO read, RMS's $GET of the terminal,
// LIB$GET_INPUT) goes ahead only when a whole line is there to read: its
// terminator, CTRL/Z, as many characters as it wants, or the end of the
// input. Until then it waits, in LEF, and its service is called again
// when the line has come (its wait's test is the same question). Whether
// more input can be had without waiting is the input stream's to say
// (TerminalSource): govax's front end knows whether keys it has read from
// the host are waiting (cmd/govax/attention.go).
//
// Each terminal gives its reads in the order they were made, as VMS's
// terminal driver queues them: a process whose read is behind another's
// on the same terminal waits for that one to finish, even if a line is
// there. A read of one terminal never waits behind a read of another
// (docs/planning/PHASE-141 - multiuser.md, subtask 3): the queue is the
// Terminal's. A read's prompt is written when the read's turn comes,
// before anyone types its line.
//
// This is only with the scheduler on (vax.process.scheduler), and an
// input stream that is a TerminalSource. Otherwise a read blocks, as it
// always has: with one process there is nobody else to run.
//
// A $QIO read that must wait doesn't make the $QIO wait
// (docs/planning/PHASE-49 - record updates and locks.md, subtask 10): as on
// VMS, the $QIO returns SS$_NORMAL with the read queued, its request in the
// terminal's queue among the other reads, and the program goes on. When the
// read's turn comes and its line is there, the scheduler's look at the
// terminals before each choice (serviceTerminals) reads it into the program's
// buffer and completes the request: IOSB, event flag, AST. A $QIOW waits for
// that completion as it waits for any pending request. The other readers (RMS's
// $GET of the terminal, LIB$GET_INPUT, the input shims) are synchronous calls,
// so they still wait in their service until their line has come.
//
// The System keeps the terminals that have reads in their queues
// (System.reading), in the order they came to have one, so the scheduler
// looks at those and no others.

// TerminalSource is an input stream that can say whether a read would
// get something at once: a byte, or the end of the input.
type TerminalSource interface {
	Ready() bool
}

// terminalRead is one read in a terminal's queue: a process's
// synchronous read (req nil), or a $QIO read left pending.
type terminalRead struct {
	env      *Environment
	prompt   string
	prompted bool

	// For a pending $QIO read: its request; the most characters it
	// takes and which end its line (for lineReady); and read, which
	// reads the line and returns the request's completion status.
	req    *ioRequest
	maxLen int
	ends   func(byte) bool
	read   func(r *bufio.Reader) ioStatus

	// On a driven terminal (driven.go): the read's parameters, for the
	// editor when the read is armed, and, for a $QIO read, how its
	// finished line completes it.
	spec   readSpec
	finish func(drivenResult) ioStatus

	// A timed $QIO read (IO$M_TIMED with a limit): limit is its time
	// limit, in VMS time units; deadline, when it runs out, set when the
	// read's turn comes and, on a driven terminal, again at each key (0
	// before then). timeout, on a host-edited terminal, reads what is
	// there when it runs out. timed is a timed line read
	// (TerminalReadOptions.Timed), whose limit may be 0: its deadline is
	// then its turn, and it reads the type-ahead only.
	limit    uint64
	deadline uint64
	timeout  func(r *bufio.Reader) ioStatus
	timed    bool
}

// pushRead puts r at the end of t's queue. A terminal whose queue was
// empty joins the System's list of terminals with reads.
func (sys *System) pushRead(t *Terminal, r *terminalRead) {
	if len(t.queue) == 0 {
		sys.reading = append(sys.reading, t)
	}

	t.queue = append(t.queue, r)
}

// removeRead takes the i'th read out of t's queue. A terminal whose
// queue is now empty leaves the System's list of terminals with reads. A
// driven terminal's driver forgets the read.
func (sys *System) removeRead(t *Terminal, i int) {
	if t.drv != nil {
		t.drv.disarm(t.queue[i])
	}

	t.queue = slices.Delete(t.queue, i, i+1)

	if len(t.queue) == 0 {
		if j := slices.Index(sys.reading, t); j >= 0 {
			sys.reading = slices.Delete(sys.reading, j, j+1)
		}
	}
}

// awaitTerminal is the first step of a terminal read wanting up to
// spec.maxLen characters, a line ending at a character for which ends is
// true: it reports whether the read must wait (ErrWait, the process
// waiting in LEF), or may read now (nil). spec.prompt is the read's
// prompt, written once, when the read's turn comes; a read that doesn't
// wait has written it when this returns. A read that went ahead calls
// terminalDone when it has its line. On a driven terminal the read's turn
// arms the editor with spec instead (driven.go); with the scheduler off,
// it is armed at once, and the read waits in the terminal's input stream.
func (env *Environment) awaitTerminal(spec readSpec, ends func(byte) bool) error {
	maxLen := spec.maxLen

	src, ok := env.consoleIn().(TerminalSource)
	if env.engine == nil || !ok {
		if term := env.terminal; term != nil && term.drv != nil {
			term.drv.arm(&terminalRead{env: env, prompt: spec.prompt, spec: spec})
		} else {
			env.writeConsole(spec.prompt)
		}

		return nil
	}

	sys, term := env.System, env.terminal

	i := slices.IndexFunc(term.queue, env.isSynchronousRead)
	if i < 0 {
		sys.pushRead(term, &terminalRead{env: env, prompt: spec.prompt, spec: spec, limit: spec.limit, timed: spec.timed})
		term.promptHead()
		i = len(term.queue) - 1
	}

	// A read at the head that an interrupt key left unarmed
	// (drivenInterruptRouted) is armed again now that it is tried again.
	term.promptHead()

	entry := term.queue[i]
	r := env.consoleReader()
	ready := func() bool {
		// A timed read whose time has run out goes ahead, to be ended
		// (expireTerminalRead).
		return len(term.queue) > 0 && term.queue[0] == entry && (lineReady(r, src, maxLen, ends) || entry.expired())
	}

	if ready() {
		return nil
	}

	return env.waitOn(sched.StateLEF, sched.ResourceNone, sched.ClassTerminalInput, ready)
}

// promptHead writes the prompt of the read at the head of t's queue, if
// it hasn't been written: on a driven terminal, it arms the read, whose
// editor echoes the prompt (driven.go).
func (t *Terminal) promptHead() {
	if len(t.queue) == 0 {
		return
	}

	r := t.queue[0]
	if r.prompted {
		return
	}

	// On a driven terminal a read doesn't start while writes made before
	// it wait (the I/O User's Reference Manual, 5.1.2.1): serviceWrites
	// arms it when they have gone.
	if len(t.writes) > 0 {
		return
	}

	r.prompted = true

	// A timed read's time starts with its prompt (the I/O User's
	// Reference Manual, table 5.6).
	if r.limit != 0 || r.timed {
		r.deadline = r.env.Clock() + r.limit
	}

	if t.drv != nil {
		t.drv.arm(r)

		return
	}

	t.write(r.prompt)
}

// isSynchronousRead reports whether t is env's synchronous read (not a
// pending $QIO read).
func (env *Environment) isSynchronousRead(t *terminalRead) bool {
	return t.env == env && t.req == nil
}

// terminalDone takes env's synchronous read out of its terminal's queue:
// it has its line, or the process is going. The next read's turn comes.
func (env *Environment) terminalDone() {
	term := env.terminal
	if term == nil {
		return
	}

	i := slices.IndexFunc(term.queue, env.isSynchronousRead)
	if i < 0 {
		return
	}

	env.System.dropTerminalRead(term, i)
}

// dropTerminalRead takes the i'th read out of t's queue. If it was the
// head, the next read's turn comes: its prompt is written, and a pending
// $QIO read whose line is already there completes.
func (sys *System) dropTerminalRead(t *Terminal, i int) {
	sys.removeRead(t, i)

	if i == 0 {
		t.promptHead()
		sys.serviceTerminal(t)
	}
}

// queueTerminalRead is a $QIO read's step before reading (ttdriver.go):
// it reports whether the read must be left pending, in the queue of term
// (its channel's terminal), because another read is ahead of it or its line (up to maxLen
// characters, ending at a character for which ends is true) isn't there
// yet. read is how the read finishes, now or later. A read that may go
// ahead has had its prompt written when this returns. Without the
// scheduler or a TerminalSource no read is ever pending.
func (env *Environment) queueTerminalRead(req *ioRequest, term *Terminal, maxLen int, prompt string, ends func(byte) bool,
	read func(*bufio.Reader) ioStatus, limit uint64, timeout func(*bufio.Reader) ioStatus) bool {
	src, ok := term.in.(TerminalSource)
	if env.engine == nil || !ok {
		term.write(prompt)

		return false
	}

	sys := env.System
	t := &terminalRead{env: env, prompt: prompt, req: req, maxLen: maxLen, ends: ends, read: read, limit: limit, timeout: timeout}

	sys.pushRead(term, t)
	term.promptHead()

	if term.queue[0] == t && lineReady(term.reader(sys), src, maxLen, ends) {
		sys.removeRead(term, 0)

		return false
	}

	return true
}

// serviceTerminals completes, on every terminal with reads, the pending
// $QIO reads whose lines are there (serviceTerminal). The scheduler
// calls it before each choice (pollEvents), so a read completes, and its
// process's wait for it ends, as soon as the line has been typed.
func (sys *System) serviceTerminals() {
	// The driven terminals' waiting writes first: a read is armed only
	// once the writes before it have gone (outq.go).
	for _, t := range slices.Clone(sys.writing) {
		sys.serviceWrites(t)
	}

	for _, t := range slices.Clone(sys.reading) {
		sys.serviceTerminal(t)
	}
}

// serviceTerminal completes the pending $QIO reads at the head of t's
// queue whose lines are there, in order, stopping at the first that must
// still wait or at a synchronous read (whose process reads its own line
// when its service is made again). A request completed meanwhile
// (cancelled) just leaves the queue.
func (sys *System) serviceTerminal(t *Terminal) {
	if t.drv != nil {
		sys.serviceDriven(t)

		return
	}

	for len(t.queue) > 0 {
		r := t.queue[0]
		if r.req == nil {
			return
		}

		read := r.read

		if !r.req.done {
			src, ok := t.in.(TerminalSource)
			if ok && !lineReady(t.reader(sys), src, r.maxLen, r.ends) {
				if !r.expired() {
					return
				}

				// Its time has run out: it gets what has come.
				read = r.timeout
			}
		}

		sys.removeRead(t, 0)

		if !r.req.done {
			r.env.completeIO(r.req, read(t.reader(sys)))
		}

		t.promptHead()
	}
}

// serviceDriven is serviceTerminal on a driven terminal: a pending $QIO
// read at the head completes when its driver has its finished line.
func (sys *System) serviceDriven(t *Terminal) {
	for len(t.queue) > 0 {
		r := t.queue[0]

		// A key typed for a timed read starts its time again.
		if t.drv.takeKeyed(r) && r.deadline != 0 {
			r.deadline = r.env.Clock() + r.limit
		}

		// A line read is its process's to finish, or, when its time has
		// run out, to end (expireTerminalRead).
		if r.req == nil {
			return
		}

		var dr drivenResult

		if !r.req.done {
			var ok bool

			if dr, ok = t.drv.take(r); !ok {
				if !r.expired() {
					return
				}

				// Its time has run out: it gets what was typed.
				dr = t.drv.expire(r)
			}
		}

		sys.removeRead(t, 0)

		if !r.req.done {
			r.env.completeIO(r.req, r.finish(dr))
		}

		t.promptHead()
	}
}

// expired reports whether r is a timed read whose time has run out.
func (r *terminalRead) expired() bool {
	return r.deadline != 0 && r.env.Clock() >= r.deadline
}

// expireTerminalRead ends env's timed line read, at the head of its
// terminal's queue, if its time has run out and its line hasn't come
// (up to maxLen characters, ending at a character for which ends is
// true): it returns the line as far as it was typed, and expired true.
// On a driven terminal that is the editor's line, which goes no
// further; on one the host edits, what the host has passed on. A line
// that came as the time ran out is left for the read.
func (env *Environment) expireTerminalRead(maxLen int, ends func(byte) bool) (typed string, expired bool) {
	term := env.terminal
	if term == nil || len(term.queue) == 0 {
		return "", false
	}

	r := term.queue[0]
	if !env.isSynchronousRead(r) || !r.expired() {
		return "", false
	}

	src, ok := env.consoleIn().(TerminalSource)
	if !ok {
		return "", false
	}

	in := env.consoleReader()
	if lineReady(in, src, maxLen, ends) {
		return "", false
	}

	if term.drv != nil {
		line, ended := term.drv.expireLine(r)
		if !ended && lineReady(in, src, maxLen, ends) {
			return "", false
		}

		typed = string(line)
	} else {
		// What has come, which lineReady found holds no line end.
		b := make([]byte, min(in.Buffered(), maxLen))
		n, _ := in.Read(b)
		typed = string(b[:n])
	}

	env.terminalDone()

	return typed, true
}

// nextTerminalDeadline is when the first timed read at the head of a
// terminal's queue runs out, and false if none is waiting.
func (sys *System) nextTerminalDeadline() (uint64, bool) {
	next, found := uint64(0), false

	for _, t := range sys.reading {
		if r := t.queue[0]; r.deadline != 0 && (!found || r.deadline < next) {
			next, found = r.deadline, true
		}
	}

	return next, found
}

// pruneTerminalQueues takes the $QIO reads that have completed without
// being read (cancelled: $CANCEL, $DASSGN, rundown) out of every
// terminal's queue.
func (sys *System) pruneTerminalQueues() {
	for _, t := range slices.Clone(sys.reading) {
		for i := len(t.queue) - 1; i >= 0; i-- {
			if r := t.queue[i]; r.req != nil && r.req.done {
				sys.dropTerminalRead(t, i)
			}
		}
	}
}

// terminalPoll is how often waitForTerminalInput looks at the terminals.
const terminalPoll = time.Millisecond

// waitForTerminalInput waits, up to limit, for a terminal with a read
// at the head of its queue to have input: the idle loop's wait when
// nothing but a key can end a wait. It reports false at once if no read
// waits on a terminal whose input stream can say.
func (sys *System) waitForTerminalInput(limit time.Duration) bool {
	var sources []TerminalSource

	for _, t := range sys.reading {
		if t.drv != nil {
			// A driven terminal is ready with a $QIO read's line as well
			// as a line read's.
			sources = append(sources, t.drv)
		} else if src, ok := t.in.(TerminalSource); ok {
			sources = append(sources, src)
		}
	}

	if len(sources) == 0 {
		return false
	}

	// Waiting for someone to type is nobody's busy time.
	defer sys.PauseBusy()()
	defer sys.markIdle()()

	ready := func() bool { return slices.ContainsFunc(sources, TerminalSource.Ready) }

	// A line's wake-up (System.Wake) ends a look's pause at once; a line
	// that has none is looked at every terminalPoll.
	pause := time.NewTimer(terminalPoll)
	defer pause.Stop()

	for deadline := time.Now().Add(limit); !ready() && time.Now().Before(deadline); {
		pause.Reset(terminalPoll)

		select {
		case <-sys.wakeup:
		case <-pause.C:
		}
	}

	return true
}

// lineReady reports whether r holds a whole line for a read of up to
// maxLen characters ending at a character for which ends is true, or
// the end of the input: whether the read can go ahead without waiting.
// It brings into r whatever src has without waiting for.
func lineReady(r *bufio.Reader, src TerminalSource, maxLen int, ends func(byte) bool) bool {
	for {
		n := r.Buffered()
		if n >= maxLen || n >= r.Size() {
			return true
		}

		if n > 0 {
			b, _ := r.Peek(n)
			if slices.ContainsFunc(b, ends) {
				return true
			}
		}

		if !src.Ready() {
			return false
		}

		// One more character (src says it won't wait), or the end of the
		// input, which the read gets at once.
		if _, err := r.Peek(n + 1); err != nil {
			return true
		}
	}
}

// lineEnd is the end of an ordinary line, as RMS's $GET and
// LIB$GET_INPUT read one: RETURN, a host line feed, or CTRL/Z.
func lineEnd(b byte) bool {
	return b == ttCarriageReturn || b == '\n' || b == ctrlZ
}
